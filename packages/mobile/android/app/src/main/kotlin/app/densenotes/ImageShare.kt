package app.densenotes

import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.view.Gravity
import android.view.inputmethod.InputMethodManager
import android.widget.LinearLayout
import mobile.Client
import org.json.JSONObject

// Android can put the same grant in both EXTRA_STREAM and ClipData. Read
// only one representation and reject a malformed batch before opening it.
@Suppress("DEPRECATION")
internal fun Intent.sharedImages(): List<Uri> {
    if (type?.startsWith("image/") != true ||
        action != Intent.ACTION_SEND && action != Intent.ACTION_SEND_MULTIPLE) return emptyList()
    return try {
        val streams = extras?.get(Intent.EXTRA_STREAM)
        val uris = when {
            streams == null -> {
                val clip = clipData ?: return emptyList()
                (0 until clip.itemCount).mapNotNull { clip.getItemAt(it).uri }
            }
            action == Intent.ACTION_SEND -> listOf(streams as? Uri ?: return emptyList())
            streams is List<*> -> streams.map { it as? Uri ?: return emptyList() }
            else -> return emptyList()
        }
        if (uris.all { it.scheme == ContentResolver.SCHEME_CONTENT && !it.authority.isNullOrBlank() }) uris
        else emptyList()
    } catch (_: RuntimeException) {
        // Extras from another app can fail to unmarshal.
        emptyList()
    }
}

internal class ImageSharePicker(
    context: Context, private val client: Client, private val uris: List<Uri>, private val cancel: () -> Unit,
    private val insert: (JSONObject, List<String>) -> Unit
) : LinearLayout(context) {
    private var worker: Thread? = null
    private var imported: List<String>? = null
    private val results = NoteSearch(context, { client.list("All notes", it) }, open = ::choose)
    private val create = context.button(context.getString(R.string.new_note)) { choose(null) }.apply {
        symbol(R.drawable.ic_add, blue)
    }
    private val status = context.label("Adding to note…", 16, neutral).apply {
        gravity = Gravity.CENTER
        accessibilityLiveRegion = ACCESSIBILITY_LIVE_REGION_POLITE
        visibility = GONE
    }

    init {
        orientation = VERTICAL
        addView(context.actionRow().apply {
            pad(4, 8)
            addView(context.icon(R.drawable.ic_close, "Cancel", cancel))
            val title = if (uris.size == 1) "Add image to" else "Add ${uris.size} images to"
            fill(context.label(title, 20, bold = true).apply { isAccessibilityHeading = true })
            addView(create)
        })
        fill(results)
        fill(status)
        results.reload()
    }

    private fun choose(note: JSONObject?) {
        if (worker != null) return
        imported?.let { finish(note, it); return }
        context.getSystemService(InputMethodManager::class.java).hideSoftInputFromWindow(windowToken, 0)
        create.visibility = GONE
        results.visibility = GONE
        status.visibility = VISIBLE
        worker = context.importImages(client, uris) { result ->
            if (!isAttachedToWindow) return@importImages
            worker = null
            val paths = result.getOrElse {
                cancel()
                context.message("Could not add the shared images. Check the files and share again.")
                return@importImages
            }
            imported = paths
            finish(note, paths)
        }
    }

    private fun finish(note: JSONObject?, paths: List<String>) {
        if (note != null) {
            // A sync may have replaced, archived or deleted the selection.
            // Keep the imported paths so a retry never needs a second read.
            val latest = client.note("All notes", note.getString("ID"))
            if (latest.isEmpty() || JSONObject(latest).getString("Revision") != note.getString("Revision")) {
                context.message("The note changed. Choose a note again.")
                results.reload()
                results.visibility = VISIBLE
                create.visibility = VISIBLE
                status.visibility = GONE
                return
            }
        }
        insert(note ?: JSONObject(client.create("")), paths)
    }

    override fun onDetachedFromWindow() {
        worker?.interrupt()
        super.onDetachedFromWindow()
    }
}
