package app.densenotes

import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.widget.LinearLayout
import android.widget.ScrollView
import mobile.Client
import mobile.Mobile
import org.json.JSONObject
import java.io.File

private const val KEY = 1
private const val DRIVE = 2

internal class Preferences(private val host: MainActivity, private val settings: JSONObject) : LinearLayout(host) {
    private val client: Client = host.client
    private val original = JSONObject(client.settings())
    private val git = host.label("", 14, neutral)
    private val drive = host.label("", 14, neutral)
    private val repo = host.field(settings.getString("Repository"), "git@host:owner/notes.git")
    private val branch = host.field(settings.getString("Branch"), "main")
    private val fingerprint = host.field(settings.getString("Fingerprint"), "SHA256:…")
    private val key = host.button("Import private key") {
        pick(KEY, Intent.ACTION_OPEN_DOCUMENT, "*/*")
    }
    private val backup = host.button("Choose backup file") {
        pick(DRIVE, Intent.ACTION_CREATE_DOCUMENT, "application/zip")
    }
    private val disable = host.button("Disable backup") {
        replace("Drive", "")
        labels()
    }

    init {
        orientation = VERTICAL
        addView(host.row().apply {
            pad(4, 4)
            addView(host.icon(R.drawable.ic_arrow_left, "Cancel", host::goBack))
            fill(host.label("Settings", 22, bold = true))
            addView(host.button("Save", ::save))
        })
        divider()
        val fields = host.column().apply {
            pad(18, 20)
            addView(host.label("Git sync", 20, bold = true))
            addView(git.apply { pad(0, 8) })
            addView(host.label("Use a private repository. Notes are plain text. Clear the address to stay offline.", 15))
            addView(host.label("SSH repository", 14, neutral).apply { pad(0, 8) })
            addView(repo)
            addView(host.label("Branch", 14, neutral).apply { pad(0, 8) })
            addView(branch)
            addView(host.label("SSH host fingerprint", 14, neutral).apply { pad(0, 8) })
            addView(fingerprint)
            addView(host.label("Verify this fingerprint with your Git host. Use a dedicated SSH key without a passphrase.", 14, neutral).apply { pad(0, 8) })
            addView(key)
            divider()
            addView(host.label("Google Drive backup", 20, bold = true).apply { pad(0, 12) })
            addView(drive)
            addView(host.label("Choose Google Drive in the file picker to back up automatically. Only this device should write to this ZIP file.", 15).apply { pad(0, 8) })
            addView(backup)
            addView(disable)
            divider()
            addView(host.button("Credits and license") {
                AlertDialog.Builder(host).setTitle("Credits and license")
                    .setMessage(Mobile.credits()).setPositiveButton("Close", null).show()
            })
        }
        fill(ScrollView(host).apply { addView(fields) })
        labels()
    }

    fun refresh(info: JSONObject) {
        git.text = info.optString("Git")
        drive.text = info.optString("Drive")
    }

    fun draft(): JSONObject = settings.put("Repository", repo.text.toString())
        .put("Branch", branch.text.toString()).put("Fingerprint", fingerprint.text.toString())

    private fun labels() {
        key.text = if (settings.getString("KeyPath").isEmpty()) "Import private key" else "Replace imported key"
        val enabled = settings.getString("Drive").isNotEmpty()
        backup.text = if (enabled) "Change backup file" else "Choose backup file"
        disable.visibility = if (enabled) VISIBLE else GONE
    }

    private fun save() {
        try {
            client.configure(draft().toString())
            release(original, settings)
            host.goBack()
        } catch (e: Exception) {
            host.message(e.message ?: "Could not save settings")
        }
    }

    // Imported keys and document grants belong only to a committed configuration or the open draft.
    private fun release(old: JSONObject, keep: JSONObject) {
        val path = old.optString("KeyPath")
        val file = File(path)
        if (path != keep.optString("KeyPath") && file.parentFile == host.filesDir &&
            file.name.matches(Regex("identity-[a-f0-9-]{36}"))) file.delete()
        val uri = old.optString("Drive")
        if (uri.isNotEmpty() && uri != keep.optString("Drive")) {
            runCatching {
                host.contentResolver.releasePersistableUriPermission(Uri.parse(uri), Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
            }
        }
    }

    fun discard() = release(settings, JSONObject(client.settings()))

    private fun replace(key: String, value: String) {
        val previous = settings.optString(key)
        settings.put(key, value)
        if (previous != original.optString(key)) release(JSONObject().put(key, previous), settings)
    }

    private fun pick(request: Int, action: String, mime: String) {
        val picker = Intent(action).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = mime
            if (request == DRIVE) {
                putExtra(Intent.EXTRA_TITLE, "Dense Notes.zip")
                addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION or Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION)
            }
        }
        try {
            host.startActivityForResult(picker, request)
        } catch (_: ActivityNotFoundException) {
            host.message("No document picker is available on this device.")
        }
    }

    fun picked(request: Int, uri: Uri) {
        val resolver = host.contentResolver
        try {
            when (request) {
                KEY -> {
                    val input = resolver.openInputStream(uri) ?: error("Cannot read key")
                    val bytes = input.use {
                        val data = ByteArray(65537)
                        var size = 0
                        while (size < data.size) {
                            val read = it.read(data, size, data.size - size)
                            if (read < 0) break
                            size += read
                        }
                        require(size < data.size) { "Key file exceeds 64 KiB" }
                        data.copyOf(size)
                    }
                    try {
                        replace("KeyPath", client.importKey(bytes))
                    } finally {
                        bytes.fill(0)
                    }
                }
                DRIVE -> {
                    resolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
                    replace("Drive", uri.toString())
                }
            }
            labels()
        } catch (e: Exception) {
            host.message(e.message ?: "Cannot use this document")
        }
    }
}
