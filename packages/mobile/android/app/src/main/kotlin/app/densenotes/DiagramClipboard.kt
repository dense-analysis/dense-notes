package app.densenotes

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.database.MatrixCursor
import android.net.Uri
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.PersistableBundle
import android.provider.OpenableColumns
import java.io.FileNotFoundException
import java.util.UUID

// A clipboard grant can read one rendered diagram. No directory, note path
// or unencrypted temporary file is exposed, even to a recipient with a grant.
class DiagramClipboard : ContentProvider() {
    companion object {
        private const val PNG = "image/png"
        @Volatile private var current: Pair<Uri, ByteArray>? = null
        @Volatile private var pending: Pair<Uri, ByteArray>? = null

        internal fun image(context: Context, png: ByteArray): ClipData {
            val uri = Uri.Builder().scheme("content").authority(context.packageName + ".diagram")
                .appendPath(UUID.randomUUID().toString()).appendPath("diagram.png").build()
            pending = uri to png
            return ClipData("Mermaid diagram", arrayOf(PNG), ClipData.Item(uri)).sensitive()
        }

        // The system may inspect the new URI while installing the clip.
        // Keep the previous grant readable if the clipboard rejects the copy.
        internal fun copied(clip: ClipData, success: Boolean) {
            if (success) current = pending?.takeIf { it.first == clip.getItemAt(0).uri }
            pending = null
        }
    }

    private fun data(uri: Uri) = (current?.takeIf { it.first == uri }
        ?: pending?.takeIf { it.first == uri })?.second
    override fun onCreate() = true
    override fun getType(uri: Uri) = if (data(uri) != null) PNG else null
    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        if (mode != "r") throw FileNotFoundException()
        val png = data(uri) ?: throw FileNotFoundException()
        return openPipeHelper(uri, PNG, null, png) { output, _, _, _, bytes ->
            // A receiving application may close its end before reading it all.
            runCatching { ParcelFileDescriptor.AutoCloseOutputStream(output).use { it.write(bytes) } }
        }
    }

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?,
                       selectionArgs: Array<out String>?, sortOrder: String?): MatrixCursor? {
        val bytes = data(uri) ?: return null
        val columns = arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE)
        val names = (projection ?: columns).filter { it in columns }.toTypedArray()
        return MatrixCursor(names, 1).apply {
            addRow(names.map { if (it == OpenableColumns.SIZE) bytes.size else "diagram.png" })
        }
    }

    override fun insert(uri: Uri, values: ContentValues?): Uri = throw UnsupportedOperationException()
    override fun update(uri: Uri, values: ContentValues?, selection: String?, args: Array<out String>?): Int =
        throw UnsupportedOperationException()
    override fun delete(uri: Uri, selection: String?, args: Array<out String>?): Int = throw UnsupportedOperationException()
}

internal fun ClipData.sensitive() = apply {
    val key = if (Build.VERSION.SDK_INT >= 33) ClipDescription.EXTRA_IS_SENSITIVE else "android.content.extra.IS_SENSITIVE"
    description.extras = PersistableBundle().apply { putBoolean(key, true) }
}

internal fun Context.copyToClipboard(clip: ClipData): Boolean {
    try {
        getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
    } catch (_: Exception) {
        DiagramClipboard.copied(clip, false)
        message("Couldn't copy the selection. Try selecting less text.")
        return false
    }
    DiagramClipboard.copied(clip, true)
    if (Build.VERSION.SDK_INT < 33) message("Copied")
    return true
}
