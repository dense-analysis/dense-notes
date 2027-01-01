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

internal class Preferences(
    private val host: MainActivity,
    private val settings: JSONObject,
    val firstRun: Boolean = false,
) : LinearLayout(host) {
    private val client: Client = host.client
    private val originalKey = JSONObject(client.settings()).getString("KeyPath")
    private val git = host.label("", 13, neutral)
    private val fields = GitFields(host, settings, firstRun,
        importKey = { pick(KEY, Intent.ACTION_OPEN_DOCUMENT, "*/*") },
        removeKey = { replaceKey("") },
    )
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
        if (firstRun) fill(fields.setupScreen(::save, host::goBack)) else showSettings()
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        if (firstRun) {
            val margin = ((MeasureSpec.getSize(widthMeasureSpec) - host.dp(520)) / 2).coerceAtLeast(0)
            setPadding(margin, 0, margin, 0)
        }
        super.onMeasure(widthMeasureSpec, heightMeasureSpec)
    }

    private fun showSettings() {
        addView(host.row().apply {
            pad(4, 4)
            addView(host.icon(R.drawable.ic_arrow_left, "Cancel", host::goBack))
            fill(host.label("Settings", 22, bold = true))
            addView(host.button("Save", ::save))
        })
        divider()
        val content = host.column().apply {
            pad(18, 6)
            addView(host.row().apply {
                pad(0, 6)
                addView(host.label("Git sync", 18, bold = true))
                fill(git.apply { gravity = Gravity.END })
            })
            addView(host.label("Use the same notes password on every device. Leave the address blank to work offline.", 14, neutral))
            addView(fields.form)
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
        fill(ScrollView(host).apply { addView(content) })
    }

    fun refresh(info: JSONObject) {
        if (firstRun) return
        val exporting = host.export.status
        val importing = host.importStatus
        export.isEnabled = importing == null && exporting == null
        importZip.isEnabled = export.isEnabled
        export.text = exporting ?: host.getString(R.string.export_plaintext)
        importZip.text = importing ?: host.getString(R.string.import_zip)
        git.text = info.optString("Git")
    }

    fun draft(): JSONObject = fields.draft().apply {
        if (!firstRun) {
            put("TrashDays", days.text.toString())
            put("BlockScreenCapture", blockCapture.isChecked)
        }
    }

    private fun save() {
        val next = draft()
        if (!firstRun) {
            val retention = days.text.toString().toIntOrNull()
            if (retention == null || retention < 1) {
                days.requestFocus()
                days.error = "Enter at least 1 day"
                return
            }
            next.put("TrashDays", retention)
        }
        try {
            try {
                client.configure(next.toString())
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
        fields.keyImported(path.isNotEmpty())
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
        } catch (e: Exception) {
            // A provider exception can contain part of the document or its URI.
            host.message(if (request == KEY) "Choose an unencrypted SSH private key up to 64 KiB."
                else e.message ?: "Cannot use this document")
        }
    }
}
