package app.densenotes

import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.Intent
import android.net.Uri
import android.text.InputType
import android.view.Gravity
import android.widget.CheckBox
import android.widget.LinearLayout
import android.widget.ScrollView
import mobile.Client
import mobile.Mobile
import org.json.JSONObject
import java.io.File
import java.io.InputStream

private const val KEY = 1
private const val EXPORT = 3
private const val IMPORT = 5 // 4 is reserved for the image picker.

// Read one extra byte to distinguish an exact 64 KiB key from an oversized
// one. Wipe the scratch array even if the provider throws on read or close.
internal fun readSSHKey(input: InputStream): SecretString {
    val data = ByteArray(65537)
    try {
        var size = 0
        input.use {
            while (size < data.size) {
                val read = it.read(data, size, data.size - size)
                if (read < 0) break
                require(read != 0)
                size += read
            }
        }
        require(size < data.size)
        return SecretString(data.copyOf(size))
    } finally {
        data.fill(0)
    }
}

internal class Preferences(private val host: MainActivity, private val settings: JSONObject) : LinearLayout(host) {
    private val client: Client = host.client
    private val originalKey = JSONObject(client.settings()).getString("KeyPath")
    private val git = host.label("", 13, neutral)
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
    private val blockCapture = CheckBox(host).apply {
        setText(R.string.block_screen_capture)
        setTextColor(ink)
        minHeight = host.dp(48)
        isChecked = settings.optBoolean("BlockScreenCapture")
    }
    private val key = host.button("Import SSH key") {
        pick(KEY, Intent.ACTION_OPEN_DOCUMENT, "*/*")
    }
    private val removeKey = host.button("Remove") {
        replaceKey("")
        labels()
    }
    private val export = host.button(host.getString(R.string.export_plaintext)) {
        AlertDialog.Builder(host).setTitle("Export all notes without encryption?")
            .setMessage("Anyone with this ZIP can read every note and its images, including archived notes and notes in Trash. " +
                "Choose a secure location for this one-time export.")
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Choose file") { _, _ -> pick(EXPORT, Intent.ACTION_CREATE_DOCUMENT, "application/zip") }
            .privateDialog().show()
    }
    private val importZip = host.button(host.getString(R.string.import_zip)) {
        val dialog = AlertDialog.Builder(host).setTitle("Import notes from a ZIP?")
            .setMessage("Choose a Dense Notes plaintext export. The ZIP stays readable. " +
                "Imported notes will sync if Git is enabled.\n\n" +
                "Identical notes are skipped. Different versions of the same note are kept as a conflict.\n\n" +
                "Moving from another app? Copy a conversion prompt for your agent.")
            .setNeutralButton("Copy prompt", null)
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Choose file") { _, _ -> pick(IMPORT, Intent.ACTION_OPEN_DOCUMENT, "application/zip") }
            .privateDialog()
        dialog.show()
        dialog.getButton(AlertDialog.BUTTON_NEUTRAL).setOnClickListener {
            host.copyToClipboard(ClipData.newPlainText("Dense Notes import instructions", Mobile.importPrompt()))
        }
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
            addView(host.row().apply {
                pad(0, 6)
                addView(host.label("Git sync", 18, bold = true))
                fill(git.apply { gravity = Gravity.END })
            })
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
            addView(host.row().apply {
                pad(0, 12)
                fill(host.column().apply {
                    addView(host.label("Days to keep notes in Trash", 18, bold = true))
                    addView(host.label("Minimum 1 day", 14, neutral))
                })
                addView(days, LayoutParams(host.dp(72), -2))
            })
            divider()
            addView(blockCapture)
            divider()
            addView(host.column().apply {
                spaceActions()
                addView(export)
                addView(importZip)
                addView(host.button("Credits and license") {
                    AlertDialog.Builder(host).setTitle("Credits and license")
                        .setMessage(Mobile.credits()).setPositiveButton("Close", null).privateDialog().show()
                })
            })
        }
        fill(ScrollView(host).apply { addView(fields) })
        labels()
    }

    fun refresh(info: JSONObject) {
        val exporting = host.export.status
        val importing = host.importStatus
        export.isEnabled = importing == null && exporting == null
        importZip.isEnabled = export.isEnabled
        export.text = exporting ?: host.getString(R.string.export_plaintext)
        importZip.text = importing ?: host.getString(R.string.import_zip)
        git.text = info.optString("Git")
    }

    fun draft(): JSONObject = settings.put("Repository", repo.text.toString())
        .put("Branch", branch.text.toString()).put("TrashDays", days.text.toString())
        .put("BlockScreenCapture", blockCapture.isChecked)

    private fun labels() {
        val imported = settings.getString("KeyPath").isNotEmpty()
        key.text = if (imported) "Replace SSH key" else "Import SSH key"
        removeKey.visibility = if (imported) VISIBLE else GONE
        refresh(JSONObject(client.status()))
    }

    private fun save() {
        val retention = days.text.toString().toIntOrNull()
        if (retention == null || retention < 1) {
            days.requestFocus()
            days.error = "Enter at least 1 day"
            return
        }
        try {
            try {
                client.configure(draft().put("TrashDays", retention).toString())
            } finally {
                // Trash cleanup can report an error after settings were saved.
                host.window.setCaptureBlocked(JSONObject(client.settings()).optBoolean("BlockScreenCapture"))
            }
            releaseKey(originalKey, settings.getString("KeyPath"))
            host.goBack()
        } catch (e: Exception) {
            host.message(e.message ?: "Could not save settings")
        }
    }

    // Only the saved key and the current draft key need to stay on disk.
    private fun releaseKey(path: String, keep: String) {
        val file = File(path)
        if (path != keep && file.parentFile == host.filesDir &&
            file.name.matches(Regex("identity-[a-f0-9-]{36}"))) file.delete()
    }

    fun discard() = releaseKey(settings.getString("KeyPath"), JSONObject(client.settings()).getString("KeyPath"))

    private fun replaceKey(path: String) {
        val previous = settings.getString("KeyPath")
        settings.put("KeyPath", path)
        if (previous != originalKey) releaseKey(previous, path)
    }

    private fun pick(request: Int, action: String, mime: String) {
        val picker = Intent(action).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = mime
            if (request == EXPORT) {
                putExtra(Intent.EXTRA_TITLE, "Dense Notes plaintext.zip")
                addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
            } else if (request == IMPORT) {
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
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
                IMPORT -> host.importNotes(uri)
                EXPORT -> host.export.start(uri)
                KEY -> {
                    val input = resolver.openInputStream(uri) ?: error("Cannot read key")
                    replaceKey(readSSHKey(input).consume(client::importKey))
                }
            }
            labels()
        } catch (e: Exception) {
            // A provider exception can contain part of the document or its URI.
            host.message(if (request == KEY) "Choose an unencrypted SSH private key up to 64 KiB."
                else e.message ?: "Cannot use this document")
        }
    }
}
