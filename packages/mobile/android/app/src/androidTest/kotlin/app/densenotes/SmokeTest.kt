package app.densenotes

import android.Manifest
import android.app.Activity
import android.app.Instrumentation
import android.content.ContentResolver
import android.content.pm.ProviderInfo
import android.database.Cursor
import android.os.Build
import android.os.Bundle
import android.os.CancellationSignal
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.provider.DocumentsContract
import android.provider.DocumentsProvider
import android.text.InputType
import android.text.method.PasswordTransformationMethod
import android.util.Base64
import android.view.ContextThemeWrapper
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.autofill.AutofillValue
import android.view.inputmethod.EditorInfo
import android.widget.CheckBox
import android.widget.EditText
import android.widget.TableLayout
import android.widget.TextView
import mobile.Client
import mobile.Mobile
import mobile.Uploader
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileNotFoundException
import java.nio.file.Files
import java.util.zip.ZipFile

// In-process only. No test documents provider is registered on the device.
private const val AUTHORITY = "app.densenotes.test.documents"
private const val PASSWORD = "dense-fixture-42"

private class BackupProvider(private val destination: File) : DocumentsProvider() {
    override fun onCreate() = true
    override fun queryRoots(projection: Array<out String>?): Cursor = error("Unexpected read")
    override fun queryDocument(documentId: String, projection: Array<out String>?): Cursor = error("Unexpected read")
    override fun queryChildDocuments(parentDocumentId: String, projection: Array<out String>?, sortOrder: String?): Cursor =
        error("Unexpected read")

    override fun openDocument(documentId: String, mode: String, signal: CancellationSignal?): ParcelFileDescriptor {
        check(mode == "wt")
        if (documentId == "unavailable") throw FileNotFoundException("Simulated provider failure")
        check(documentId == "backup.zip")
        return ParcelFileDescriptor.open(destination, ParcelFileDescriptor.parseMode(mode))
    }
}

// Platform instrumentation with its own notebook. Existing notes and configuration stay untouched.
class SmokeTest : Instrumentation() {
    private lateinit var params: Bundle

    override fun onCreate(arguments: Bundle?) {
        params = arguments ?: Bundle()
        start()
    }

    override fun onStart() {
        val result = Bundle().apply {
            putString("class", SmokeTest::class.java.name)
            putString("test", "offlineMarkdown")
            putInt("numtests", 1)
            putInt("current", 1)
        }
        sendStatus(1, result)
        val failure = runCatching {
            offlineMarkdown()
            if (params.containsKey("port")) roundTrip()
        }.exceptionOrNull()
        if (failure != null) {
            result.putString("stack", failure.stackTraceToString())
            sendStatus(-2, result)
            finish(Activity.RESULT_CANCELED, result)
        } else {
            sendStatus(0, result)
            result.putString("stream", "\nOK (1 test)\n")
            finish(Activity.RESULT_OK, result)
        }
    }

    // The host integration test provides an ephemeral key and forwarded SSH port.
    private fun roundTrip() {
        val folder = Files.createTempDirectory(targetContext.cacheDir.toPath(), "roundtrip-").toFile()
        val client = Mobile.open(folder.absolutePath, PASSWORD, true, Uploader { _, _ -> error("Unexpected backup") })
        try {
            val key = client.importKey(Base64.decode(params.getString("key"), Base64.DEFAULT))
            val port = requireNotNull(params.getString("port")).toInt()
            val settings = JSONObject(client.settings())
                .put("Repository", "ssh://git@127.0.0.1:${port}/notes.git")
                .put("Branch", "main")
                .put("KeyPath", key)
            client.configure(settings.toString())
            awaitSync(client)
            val notes = JSONArray(client.list("All notes", "Cross device"))
            val note = (0 until notes.length()).map(notes::getJSONObject).single { it.getString("Title") == "Cross device" }
            check(note.getString("Text") == "- [ ] From desktop")
            client.save(note.put("Text", "- [x] From desktop").toString())
            client.runNow()
            awaitSync(client, previousSuccess = true)
        } finally {
            client.close()
            folder.deleteRecursively()
        }
    }

    private fun awaitSync(client: Client, previousSuccess: Boolean = false) {
        val start = SystemClock.elapsedRealtime()
        var working = false
        while (true) {
            val status = JSONObject(client.status()).getString("Git")
            val elapsed = SystemClock.elapsedRealtime() - start
            if (status.startsWith("Working")) working = true
            if (status.startsWith("Updated ") && (!previousSuccess || working || elapsed > 8000)) return
            check(elapsed < 75000) { "Git sync timed out. $status" }
            Thread.sleep(100)
        }
    }

    private fun passwordFields(context: ContextThemeWrapper) {
        for (setup in listOf(false, true)) {
            var submitted: String? = null
            val form = Unlock(context, setup) { submitted = it }
            val fields = form.descendants().filterIsInstance<EditText>().toList()
            check(fields.size == if (setup) 2 else 1)
            for (field in fields) {
                check(field.inputType and InputType.TYPE_MASK_VARIATION == InputType.TYPE_TEXT_VARIATION_PASSWORD)
                check(field.transformationMethod is PasswordTransformationMethod)
                check(field.autofillHints?.single() == if (setup) "newPassword" else "password")
                check(!field.isSaveEnabled && field.importantForAutofill == View.IMPORTANT_FOR_AUTOFILL_YES)
            }
            if (setup) {
                fields.first().setText(PASSWORD)
                fields.last().setText("different password")
                fields.last().onEditorAction(EditorInfo.IME_ACTION_DONE)
                check(submitted == null)
            }
            fields.forEach { it.autofill(AutofillValue.forText(PASSWORD)) }
            fields.last().onEditorAction(EditorInfo.IME_ACTION_DONE)
            check(submitted == PASSWORD)
            form.commitAutofill()
            check(fields.all { it.isEnabled && it.autofillValue?.textValue?.toString() == PASSWORD })
        }
    }

    private fun formatting(context: ContextThemeWrapper) {
        var text = ""
        val page = MarkdownEditor(context, "") { text = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun tool(label: String) = check(page.toolbar.descendants().first { it.contentDescription == label }.performClick())
        fun enter() = check(field().onKeyDown(KeyEvent.KEYCODE_ENTER,
            KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_ENTER)))
        tool("Checklist")
        field().append("Pack")
        field().setSelection(4)
        page.descendants().filterIsInstance<CheckBox>().single().performClick()
        enter()
        check(text == "- [x] Pack\n- [ ] ")
        check(page.descendants().filterIsInstance<CheckBox>().map { it.isChecked }.toList() == listOf(true, false))
        check(field().text.isEmpty())
        check(field().onCreateInputConnection(EditorInfo())!!.commitText("\n", 1))
        check(text == "- [x] Pack\n\n")
        field().append("Trip")
        field().selectAll()
        tool("Bold")
        check(text == "- [x] Pack\n\n**Trip**")
        check(JSONArray(Mobile.parse(text)).getJSONObject(1).getString("Kind") == "paragraph")
        tool("Insert table")
        fun grid() = page.descendants().filterIsInstance<TableLayout>().single()
        check(grid().childCount == 2 && field().text.isEmpty())
        field().append("Day")
        field().onEditorAction(EditorInfo.IME_ACTION_NEXT)
        field().append("Plan")
        tool("Insert column to the right")
        check((grid().getChildAt(0) as ViewGroup).childCount == 3)
        check(page.editTable("removeColumn"))
        tool("Insert row below")
        check(grid().childCount == 3)
        check(page.editTable("removeRow") && grid().childCount == 2)
        field().append("Tea | coffee")
        field().onEditorAction(EditorInfo.IME_ACTION_NEXT)
        check(grid().childCount == 3)
        tool("Finish editing table")
        check(page.descendants().none { it is MarkdownInput })
        page.descendants().first { it.contentDescription == "Add a paragraph" }.performClick()
        field().append("After")
        check(text.contains("Day | Plan") && text.contains("Tea \\| coffee") && text.endsWith("\n\nAfter"))
        page.finishBlock()
        check(grid().childCount == 3)
    }

    private fun conflictResolution(client: Client) {
        val initial = JSONObject(client.create("plans")).put("Title", "Plans")
        val original = client.save(initial.toString())
        val first = JSONObject(client.save(JSONObject(original).put("Text", "First version").toString()))
        val second = JSONObject(client.save(JSONObject(original).put("Text", "Second version").toString()))
        val id = first.getString("ID")
        val other = second.getString("ID")
        val snapshot = client.conflicts(id)
        val versions = JSONArray(snapshot)
        check(versions.length() == 2 && JSONArray(client.conflicts(other)).length() == 2)
        check(JSONObject(client.note("All notes", id)).getBoolean("HasConflict"))
        var chosen: Set<String>? = null
        var failure: Throwable? = null
        runOnMainSync {
            failure = runCatching {
                val picker = ConflictPicker(ContextThemeWrapper(targetContext, R.style.AppTheme), versions, id)
                val text = picker.descendants().filterIsInstance<TextView>().map { it.text.toString() }.toList()
                check("First version" in text && "Second version" in text)
                check(picker.selected == setOf(id))
                val boxes = picker.descendants().filterIsInstance<CheckBox>().toList()
                boxes.single { !it.isChecked }.performClick()
                check(picker.selected == setOf(id, other))
                boxes[if (versions.getJSONObject(0).getString("ID") == id) 0 else 1].performClick()
                chosen = picker.selected
            }.exceptionOrNull()
        }
        failure?.let { throw it }
        check(chosen == setOf(other))
        client.resolve(snapshot, JSONArray(chosen).toString())
        check(JSONArray(client.conflicts(other)).length() == 0)
        check(JSONObject(client.note("All notes", other)).getString("Text") == "Second version")
        check(JSONObject(client.note("Trash", id)).getString("Text") == "First version")
    }

    private fun plaintextZip(client: Client, folder: File) {
        val archive = File(folder, "plaintext.zip")
        val archived = JSONObject(client.create("history")).put("Archived", true).put("Text", "Older note")
        client.save(archived.toString())
        val settings = client.settings()
        val progress = mutableListOf<Long>()
        val stream = archive.outputStream()
        stream.use { output ->
            client.exportTo(output) { done, total ->
                check(total == 5L)
                progress.add(done)
            }
        }
        check(progress == (0L..5L).toList())
        ZipFile(archive).use { zip ->
            val entries = zip.entries().asSequence().toList()
            check(entries.size == 5 && entries.all { it.name.startsWith("notes/") && it.name.endsWith(".md") })
            val files = entries.map { entry -> zip.getInputStream(entry).bufferedReader().use { it.readText() } }
            check(files.any { it.endsWith("First version") && "\"Trashed\":true" in it })
            check(files.any { it.endsWith("Older note") && "\"Archived\":true" in it })
            check(files.any { "Simple text" in it } && files.none { PASSWORD in it })
        }
        // A closed destination must propagate its write error across the binding.
        check(runCatching { client.exportTo(stream) { _, _ -> } }.isFailure)
        check(client.settings() == settings)
    }

    private fun offlineMarkdown() {
        val credits = Mobile.credits()
        check("Standard Notes" in credits && "Dense Analysis" in credits && "Free Software Foundation" in credits)
        targetContext.assets.open("THIRD-PARTY.txt").use { check(it.read() >= 0) }
        val folder = Files.createTempDirectory(targetContext.cacheDir.toPath(), "offline-").toFile()
        try {
            val output = File(folder, "backup.zip")
            val uploader = if (Build.VERSION.SDK_INT >= 29) {
                val provider = BackupProvider(output)
                provider.attachInfo(targetContext, ProviderInfo().apply {
                    authority = AUTHORITY
                    exported = true
                    grantUriPermissions = true
                    readPermission = Manifest.permission.MANAGE_DOCUMENTS
                    writePermission = Manifest.permission.MANAGE_DOCUMENTS
                })
                documentBackup(ContentResolver.wrap(provider))
            } else Uploader { _, _ -> throw FileNotFoundException("Simulated provider failure") }
            val html = """<h2>Test</h2><table><tr><th>Field</th></tr>
                <tr><td><font color="red">Plain text</font></td></tr></table>"""
            val source = "👋 café\n\n" + Mobile.paste("", html) + "\n\n- [ ] Done"
            check("Plain text" in source && "color=" !in source)
            check(Mobile.checklistSummary(source) == "0 of 1 checked")
            var edited = source
            var renderFailure: Throwable? = null
            runOnMainSync {
                renderFailure = runCatching {
                    val themed = ContextThemeWrapper(targetContext, R.style.AppTheme)
                    passwordFields(themed)
                    formatting(themed)
                    val page = MarkdownEditor(themed, source) { edited = it }
                    check(!page.markdown)
                    fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
                    fun click(text: String) = page.descendants().filterIsInstance<TextView>()
                        .first { it.text.toString() == text }.performClick()
                    check(page.descendants().any { it is TableLayout && it.childCount == 2 })
                    check(click("Test"))
                    check(field().text.toString() == "## Test" && field().selectionStart == 3)
                    field().append(" 📝")
                    check(edited == source.replace("Test", "Test 📝"))
                    page.descendants().filterIsInstance<CheckBox>().single().performClick()
                    check(Mobile.checklistSummary(edited) == "1 of 1 checked")
                    check(click("Plain text"))
                    check(page.descendants().any { it is TableLayout && it.childCount == 2 })
                    check(page.caret == edited.indexOf("Plain text"))
                    page.switchMode()
                    check(page.markdown && field().text.toString() == edited)
                    check(field().selectionStart == edited.indexOf("Plain text"))
                    field().text.replace(field().selectionStart, field().selectionStart + 5, "Simple")
                    page.switchMode()
                    check(!page.markdown && click("Simple text"))
                    check(edited == source.replace("Test", "Test 📝").replace("[ ]", "[x]").replace("Plain", "Simple"))
                    val cursor = page.caret
                    page.finishBlock()
                    check(page.descendants().none { it is MarkdownInput })
                    page.restore(false, cursor, true)
                    check(page.caret == cursor && field().text.contains("Simple text"))
                }.exceptionOrNull()
            }
            renderFailure?.let { throw it }
            check("- [x] Done" in edited)
            check(Mobile.needsSetup(folder.absolutePath))
            val client = Mobile.open(folder.absolutePath, PASSWORD, true, uploader)
            try {
                val note = JSONObject(client.create("test")).put("Title", "Offline check").put("Text", edited)
                val saved = client.save(note.toString())
                val path = "notes/" + JSONObject(saved).getString("ID") + ".md"
                val disk = File(folder, path).readText()
                check("Offline check" !in disk && "Simple text" !in disk && PASSWORD !in disk)
                check(!output.exists())
                val settings = JSONObject(client.settings())
                check(settings.getInt("TrashDays") == 30)
                check(runCatching { client.configure(settings.put("TrashDays", 9).toString()) }.isFailure)
                settings.put("TrashDays", 14)
                if (Build.VERSION.SDK_INT >= 29) {
                    output.writeBytes(ByteArray(65536))
                    val uri = DocumentsContract.buildDocumentUri(AUTHORITY, "backup.zip")
                    client.configure(settings.put("Drive", uri.toString()).toString())
                    awaitBackup(client, "Updated ")
                    ZipFile(output).use { zip ->
                        val entries = zip.entries().asSequence().toList()
                        check(entries.size == 3 && zip.getEntry("notes/vault") != null)
                        check(entries.count { it.name.startsWith("notes/") && it.name.endsWith(".md") } == 2)
                        val entry = requireNotNull(zip.getEntry(path))
                        val backup = zip.getInputStream(entry).bufferedReader().use { it.readText() }
                        check("Offline check" !in backup && "Simple text" !in backup && PASSWORD !in backup)
                    }
                }
                val unavailable = DocumentsContract.buildDocumentUri(AUTHORITY, "unavailable")
                client.configure(settings.put("Drive", unavailable.toString()).toString())
                awaitBackup(client, "backup failed")
                client.configure(settings.put("Drive", "").toString())
                client.save(saved)
            } finally {
                client.close()
            }
            check(!Mobile.needsSetup(folder.absolutePath))
            check(runCatching { Mobile.open(folder.absolutePath, "incorrect password", false, uploader).close() }.isFailure)
            val reopened = Mobile.open(folder.absolutePath, PASSWORD, false, uploader)
            try {
                check(JSONObject(reopened.settings()).getInt("TrashDays") == 14)
                val found = JSONArray(reopened.list("#test", "Offline check"))
                check(found.length() == 1 && found.getJSONObject(0).getString("Text") == edited)
                check(JSONObject(reopened.note("All notes", found.getJSONObject(0).getString("ID"))).getString("Text") == edited)
                conflictResolution(reopened)
                plaintextZip(reopened, folder)
            } finally {
                reopened.close()
            }
        } finally {
            folder.deleteRecursively()
        }
    }

    private fun awaitBackup(client: Client, expected: String) {
        val start = SystemClock.elapsedRealtime()
        while (true) {
            val status = JSONObject(client.status()).getString("Drive")
            if (status.startsWith(expected)) return
            check(SystemClock.elapsedRealtime() - start < 30000) { "Backup timed out. $status" }
            Thread.sleep(100)
        }
    }

    private fun View.descendants(): Sequence<View> = sequence {
        yield(this@descendants)
        if (this@descendants is ViewGroup) {
            for (i in 0 until childCount) yieldAll(getChildAt(i).descendants())
        }
    }
}
