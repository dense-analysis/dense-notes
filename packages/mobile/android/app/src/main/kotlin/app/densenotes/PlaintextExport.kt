package app.densenotes

import android.content.ContentResolver
import android.net.Uri
import mobile.Client
import mobile.ExportSink
import java.io.OutputStream
import kotlin.concurrent.thread

internal fun Client.exportTo(output: OutputStream, onProgress: (Long, Long) -> Unit) {
    exportPlaintext(object : ExportSink {
        override fun writeChunk(data: ByteArray) = output.write(data)
        override fun progress(done: Long, total: Long) = onProgress(done, total)
    })
}

// One export per open notebook. Polling the latest count avoids queuing UI
// work for every note. Leaving Settings doesn't start another export.
internal class PlaintextExport(private val host: MainActivity) {
    @Volatile var status: String? = null
        private set

    fun start(uri: Uri) {
        if (status != null) return
        require(uri.scheme == ContentResolver.SCHEME_CONTENT) { "Choose a new ZIP document." }
        status = "Preparing export…"
        val resolver = host.applicationContext.contentResolver
        thread(name = "Plaintext ZIP export") {
            val message = try {
                val stream = resolver.openOutputStream(uri, "wt") ?: error("Cannot open ZIP")
                stream.use { output ->
                    host.client.exportTo(output) { done, total -> status = "Exporting $done of $total notes…" }
                }
                "Plaintext ZIP exported."
            } catch (e: Exception) {
                "Export failed. Delete any partial ZIP. " + e.message.orEmpty()
            }
            host.runOnUiThread {
                status = null
                if (!host.isDestroyed && !host.isFinishing) host.message(message)
            }
        }
    }
}
