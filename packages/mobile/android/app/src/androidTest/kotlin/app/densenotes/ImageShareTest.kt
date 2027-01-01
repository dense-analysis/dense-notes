package app.densenotes

import android.app.Instrumentation
import android.content.ClipData
import android.content.Intent
import android.graphics.Rect
import android.net.Uri
import android.widget.EditText
import android.widget.ListView
import android.widget.ScrollView
import android.widget.TextView
import mobile.Client
import org.json.JSONObject

internal fun Instrumentation.imageShareChecks(client: Client, png: ByteArray): String {
    fun share(action: String = Intent.ACTION_SEND, type: String = "image/png") =
        Intent(action).setType(type).setPackage(targetContext.packageName)
    val multiple = share(Intent.ACTION_SEND_MULTIPLE, "image/*")
    val text = share(type = "text/plain")
    for (intent in listOf(share(), multiple, text)) {
        check(intent.resolveActivity(targetContext.packageManager)?.className == MainActivity::class.java.name)
    }

    // Use a real provider stream without putting a picture on the system clipboard.
    val clip = DiagramClipboard.image(targetContext, png)
    val uri = checkNotNull(clip.getItemAt(0).uri)
    val path = try {
        val single = share().putExtra(Intent.EXTRA_STREAM, uri).putExtra(Intent.EXTRA_TEXT, "Screenshot")
        check(single.sharedImages() == listOf(uri))
        single.clipData = clip
        check(single.sharedImages() == listOf(uri))
        val fallback = share().apply { clipData = clip }.sharedImages().single()
        check(targetContext.contentResolver.readImage(fallback).contentEquals(png))
        shareDestinations(client, single.sharedImages())
    } finally {
        DiagramClipboard.copied(clip, false)
    }
    val second = Uri.parse("content://photos/second")
    val streams = arrayListOf(uri, second)
    multiple.putParcelableArrayListExtra(Intent.EXTRA_STREAM, streams)
    check(multiple.sharedImages() == streams)
    multiple.removeExtra(Intent.EXTRA_STREAM)
    multiple.clipData = ClipData("Pictures", arrayOf("image/png"), ClipData.Item(uri)).apply {
        addItem(ClipData.Item(second))
    }
    check(multiple.sharedImages() == streams)
    check(text.putExtra(Intent.EXTRA_STREAM, uri).sharedImages().isEmpty())
    check(share(Intent.ACTION_VIEW).putExtra(Intent.EXTRA_STREAM, uri).sharedImages().isEmpty())
    check(share().sharedImages().isEmpty())
    check(share().putExtra(Intent.EXTRA_STREAM, "invalid").sharedImages().isEmpty())
    for (bad in listOf("file:///private.png", "https://example.org/image.png")) {
        check(share().putExtra(Intent.EXTRA_STREAM, Uri.parse(bad)).sharedImages().isEmpty())
        val mixed = arrayListOf(uri, Uri.parse(bad))
        check(multiple.putParcelableArrayListExtra(Intent.EXTRA_STREAM, mixed).sharedImages().isEmpty())
    }
    return path
}

private fun Instrumentation.shareDestinations(client: Client, images: List<Uri>) = withEditorWindow { host ->
    var cancelled = false
    val choices = mutableListOf<Pair<JSONObject, List<String>>>()
    fun picker() = ImageSharePicker(host, client, images, { cancelled = true }) { note, paths ->
        choices.add(note to paths)
    }.also { host.setContentView(it) }

    ui {
        check(picker().tree().single { it.contentDescription == "Cancel" }.performClick())
        check(cancelled && choices.isEmpty())
        check(picker().tree().filterIsInstance<TextView>().single { it.text.toString() == "New note" }.performClick())
    }
    await("import into new note") { choices.isNotEmpty() }
    val list = ui {
        val (draft, paths) = choices.single()
        check(draft.getLong("Updated") == 0L && draft.getString("Text").isEmpty())
        check(paths.single().startsWith("images/"))
        val existing = picker()
        val search = existing.tree().filterIsInstance<EditText>().single()
        val list = existing.tree().filterIsInstance<ListView>().single()
        // The temporary notebook also contains an archived and a trashed note.
        check(list.count == JSONObject(client.counts()).getInt("All notes"))
        // The guide also matches "offline" and "check" in "Checklist".
        // Include a word from the destination's body to narrow the search.
        search.setText("Simple Offline check")
        check(list.count == 1)
        // Simulate a sync between rendering the row and choosing it.
        client.save(list.getItemAtPosition(0).toString())
        check(list.performItemClick(list.adapter.getView(0, null, list), 0, 0L))
        list
    }
    await("refresh after a stale share destination") { list.isShown }
    ui {
        check(choices.size == 1)
        check(list.performItemClick(list.adapter.getView(0, null, list), 0, 0L))
    }
    await("import into existing note") { choices.size == 2 }
    val preview = ui {
        val (note, paths) = choices.last()
        check(note.getString("Title") == "Offline check")
        check("Simple text" in note.getString("Text"))
        // Append both imports to a long note as a single ordered edit.
        val before = "Paragraph\n\n".repeat(40)
        val edits = mutableListOf<String>()
        val body = MarkdownEditor(host, before, client) { edits.add(it) }
        val first = choices.first().second.single()
        body.insertImages(listOf(first, paths.single()), before.length, reveal = true)
        val after = edits.single()
        check(after.startsWith(before) && after.indexOf(first) in before.length until after.indexOf(paths.single()))
        host.setContentView(ScrollView(host).apply { addView(body) })
        body.tree().filterIsInstance<ImagePreview>().first()
    }
    await("scroll to the shared image") { preview.drawable != null && preview.getLocalVisibleRect(Rect()) }
    choices.last().second.single()
}
