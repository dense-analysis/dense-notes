package app.densenotes

import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.text.InputType
import android.view.Gravity
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import mobile.Client
import mobile.Mobile
import org.json.JSONObject
import java.io.File

private const val KEY = 1
private const val DRIVE = 2
private const val EXPORT = 3

internal class Preferences(private val host: MainActivity, private val settings: JSONObject) : LinearLayout(host) {
    private val client: Client = host.client
    private val original = JSONObject(client.settings())
    private val git = host.label("", 13, neutral)
    private val drive = host.label("", 13, neutral)
    private val repo = host.field(settings.getString("Repository"), "git@host:owner/notes.git").apply {
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
    }
    private val branch = host.field(settings.getString("Branch"), "main").apply {
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
    }
    private val days = host.field(settings.optString("TrashDays", "30"), "30").apply {
        inputType = InputType.TYPE_CLASS_NUMBER
        contentDescription = "Days to keep notes in Trash"
        gravity = Gravity.CENTER
    }
    private val key = host.button("Import SSH key") {
        pick(KEY, Intent.ACTION_OPEN_DOCUMENT, "*/*")
    }
    private val removeKey = host.button("Remove") {
        replace("KeyPath", "")
        labels()
    }
    private val backup = host.button("Choose Google Drive") {
        pick(DRIVE, Intent.ACTION_CREATE_DOCUMENT, "application/zip")
    }
    private val disable = host.button("Turn off") {
        replace("Drive", "")
        labels()
    }
    private val export = host.button(host.getString(R.string.export_plaintext)) {
        AlertDialog.Builder(host).setTitle("Export all notes without encryption?")
            .setMessage("Anyone with this ZIP can read every note and its images, including archived notes and notes in Trash. " +
                "Choose a secure location for this one-time export.")
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Choose file") { _, _ -> pick(EXPORT, Intent.ACTION_CREATE_DOCUMENT, "application/zip") }
            .show()
    }
    private val forget = host.button("Forget saved unlock") {
        AlertDialog.Builder(host).setTitle("Forget the unlock on this device?")
            .setMessage("Your notes will stay open now. Next time, enter your notes password to unlock and " +
                "remember this device again. Make sure you have your password first. There is no password reset.")
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Forget") { _, _ -> host.forgetUnlock() }
            .show()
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
            pad(18, 6)
            fun heading(name: String, status: TextView) {
                addView(host.row().apply {
                    pad(0, 6)
                    addView(host.label(name, 18, bold = true))
                    fill(status.apply { gravity = Gravity.END })
                })
            }
            heading("Git sync", git)
            addView(host.label("Use the same notes password on every device. Leave the address blank to work offline.", 14, neutral))
            addView(host.row().apply {
                pad(0, 6)
                fill(host.column().apply {
                    addView(host.label("SSH repository", 13, neutral).apply { pad(0, 3) })
                    addView(repo)
                })
                addView(host.column().apply {
                    addView(host.label("Branch", 13, neutral).apply { pad(0, 3) })
                    addView(branch)
                }, LayoutParams(host.dp(94), -2).apply { marginStart = host.dp(10) })
            })
            addView(host.label("Choose a private key without a passphrase. The first connection remembers this host.", 14, neutral))
            addView(host.actionRow().apply { addView(key); addView(removeKey) })
            divider()
            heading("Google Drive backup", drive)
            addView(host.label("Select Drive in the file picker and save a ZIP for this device. Backups update automatically. Notes still work if a backup fails.", 14, neutral))
            addView(host.actionRow().apply { addView(backup); addView(disable) })
            divider()
            addView(host.row().apply {
                pad(0, 12)
                fill(host.column().apply {
                    addView(host.label("Empty trash after", 18, bold = true))
                    addView(host.label("Minimum 10 days", 14, neutral))
                })
                addView(days, LayoutParams(host.dp(72), -2))
                addView(host.label("days", 15).apply { pad(8, 0) })
            })
            divider()
            addView(host.column().apply {
                spaceActions()
                addView(forget)
                addView(export)
                addView(host.button("Credits and license") {
                    AlertDialog.Builder(host).setTitle("Credits and license")
                        .setMessage(Mobile.credits()).setPositiveButton("Close", null).show()
                })
            })
        }
        fill(ScrollView(host).apply { addView(fields) })
        labels()
    }

    fun refresh(info: JSONObject) {
        forget.visibility = if (host.remembersUnlock) VISIBLE else GONE
        val status = host.export.status
        export.isEnabled = status == null
        export.text = status ?: host.getString(R.string.export_plaintext)
        git.text = info.optString("Git")
        drive.text = when {
            original.optString("Drive") == settings.optString("Drive") -> info.optString("Drive")
            settings.optString("Drive").isEmpty() -> "Off after saving"
            else -> "Ready to save"
        }
    }

    fun draft(): JSONObject = settings.put("Repository", repo.text.toString())
        .put("Branch", branch.text.toString()).put("TrashDays", days.text.toString())

    private fun labels() {
        val imported = settings.getString("KeyPath").isNotEmpty()
        key.text = if (imported) "Replace SSH key" else "Import SSH key"
        removeKey.visibility = if (imported) VISIBLE else GONE
        val enabled = settings.getString("Drive").isNotEmpty()
        backup.text = if (enabled) "Change backup file" else "Choose Google Drive"
        disable.visibility = if (enabled) VISIBLE else GONE
        refresh(JSONObject(client.status()))
    }

    private fun save() {
        val retention = days.text.toString().toIntOrNull()
        if (retention == null || retention < 10) {
            days.requestFocus()
            days.error = "Enter at least 10 days"
            return
        }
        try {
            client.configure(draft().put("TrashDays", retention).toString())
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
            } else if (request == EXPORT) {
                putExtra(Intent.EXTRA_TITLE, "Dense Notes plaintext.zip")
                addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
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
                EXPORT -> {
                    require(uri.toString() !in listOf(original.optString("Drive"), settings.optString("Drive"))) {
                        "Choose a new ZIP separate from your automatic backup."
                    }
                    host.export.start(uri)
                }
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
