package app.densenotes

import android.Manifest
import android.app.Activity
import android.app.Instrumentation
import android.content.ContentResolver
import android.content.ContextWrapper
import android.content.pm.ProviderInfo
import android.database.Cursor
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.os.Build
import android.os.Bundle
import android.os.CancellationSignal
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.provider.DocumentsContract
import android.provider.DocumentsProvider
import android.security.keystore.KeyInfo
import android.text.InputType
import android.text.method.PasswordTransformationMethod
import android.text.style.StrikethroughSpan
import android.text.style.StyleSpan
import android.text.style.TypefaceSpan
import android.util.Base64
import android.view.ContextThemeWrapper
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.autofill.AutofillValue
import android.view.inputmethod.EditorInfo
import android.widget.CheckBox
import android.widget.EditText
import android.widget.ImageView
import android.widget.TableLayout
import android.widget.TextView
import mobile.Client
import mobile.Mobile
import mobile.Uploader
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileNotFoundException
import java.nio.file.Files
import java.security.KeyStore
import java.util.UUID
import java.util.zip.ZipFile
import javax.crypto.SecretKey
import javax.crypto.SecretKeyFactory

// In-process only. No test documents provider is registered on the device.
private const val AUTHORITY = "app.densenotes.test.documents"
private const val PASSWORD = "dense-fixture-42"
private const val WELCOME_IMAGE = "images/9551c555-9ed6-4dec-a0f6-9c994ca4b672.png"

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

    private fun savedUnlock(folder: File, uploader: Uploader) {
        val dir = folder.absolutePath
        val alias = "test-unlock-" + UUID.randomUUID()
        val local = DeviceUnlock(targetContext, alias)
        val wrapped = File(targetContext.noBackupFilesDir, alias)
        val record = File(folder, "device.unlock")
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        fun withPassword(block: (Client) -> Unit) {
            val client = Mobile.open(dir, PASSWORD, false, uploader)
            try {
                block(client)
            } finally {
                client.close()
            }
        }
        try {
            check(Mobile.deviceID(dir).isNotBlank() && local.openIfSaved(dir, uploader) == null)
            withPassword { client ->
                // A failed private file write must leave the notebook usable,
                // with neither the Keystore alias nor the Go record remaining.
                val blocked = File(folder, "unavailable").apply { writeText("file") }
                val broken = object : ContextWrapper(targetContext) {
                    override fun getNoBackupFilesDir() = blocked
                }
                check(!DeviceUnlock(broken, alias).remember(dir, client))
                check(!store.containsAlias(alias) && !record.exists())
                check(local.remember(dir, client))
            }
            val key = store.getKey(alias, null) as SecretKey
            val factory = SecretKeyFactory.getInstance("AES", "AndroidKeyStore")
            val info = factory.getKeySpec(key, KeyInfo::class.java) as KeyInfo
            check(key.encoded == null && info.keySize == 256 && !info.isUserAuthenticationRequired)
            check(info.blockModes.toList() == listOf("GCM"))
            check(wrapped.length() == 60L && PASSWORD !in wrapped.readText() && PASSWORD !in record.readText())
            val saved = wrapped.readBytes()
            val reopened = checkNotNull(DeviceUnlock(targetContext, alias).openIfSaved(dir, uploader))
            try {
                check("Simple text" in reopened.list("#test", "Offline check"))
            } finally {
                reopened.close()
            }
            wrapped.writeBytes(saved.clone().apply { this[lastIndex] = (last().toInt() xor 1).toByte() })
            check(local.openIfSaved(dir, uploader) == null)
            withPassword { client ->
                check(local.remember(dir, client))
                local.forget(client)
                check(!wrapped.exists() && !record.exists() && !store.containsAlias(alias))
                check("Simple text" in client.list("#test", "Offline check"))
            }
            check(local.openIfSaved(dir, uploader) == null)
        } finally {
            if (store.containsAlias(alias)) store.deleteEntry(alias)
            wrapped.delete()
        }
    }

    private fun inlineEditing(context: ContextThemeWrapper) {
        var source = ""
        val page = MarkdownEditor(context, "") { source = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        val editor = field()
        val ime = checkNotNull(editor.onCreateInputConnection(EditorInfo()))
        val syntax = "**bar** *one* _two_ ~~gone~~ `x`"
        for (c in syntax) check(ime.commitText(c.toString(), 1))
        check(source == "**bar** **one** _two_ ~~gone~~ `x`" && field() === editor) { source }
        val text = editor.text
        check(text.toString() == "bar one two gone x" && editor.selectionEnd == text.length)
        fun style(i: Int) = text.getSpans(i, i + 1, StyleSpan::class.java).single().style
        check(style(0) == Typeface.BOLD && style(4) == Typeface.BOLD && style(8) == Typeface.ITALIC)
        check(text.getSpans(12, 13, StrikethroughSpan::class.java).size == 1)
        check(text.getSpans(17, 18, TypefaceSpan::class.java).single().family == "monospace")
        editor.setSelection(1)
        check(ime.commitText("e", 1) && source.startsWith("**bear**"))
        check(editor.selectionEnd == 2 && page.caret == 4)
        page.switchMode()
        check(field().text.toString() == source && field().selectionStart == 4)
        page.switchMode()
        page.restore(false, 4, true)
        check(field().selectionStart == 2 && field().text.startsWith("bear"))
        field().selectAll()
        field().insertMarkdown("A **B** and _C_ D")
        check(field().text.toString() == "A B and C D")
        field().text.delete(1, 9)
        check(source == "A D" && field().text.toString() == "A D")
        field().selectAll()
        field().insertMarkdown(Mobile.paste("", "<p><b>Bold</b></p>"))
        check(field().text.toString().trim() == "Bold" && "**Bold**" in source)

        page.replace("")
        field().insertMarkdown("## Heading")
        check(field().typeface.isBold && field().text.toString() == "Heading")
        field().setSelection(0)
        check(field().onCreateInputConnection(EditorInfo())!!.deleteSurroundingText(1, 0))
        check(source == "Heading" && !field().typeface.isBold)
        field().insertMarkdown("# ")
        field().setSelection(field().length())
        check(field().onKeyDown(KeyEvent.KEYCODE_ENTER, KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_ENTER)))
        field().append("After")
        check(source.startsWith("# Heading\n") && source.endsWith("After") && !field().typeface.isBold)
        val code = "```text\n**literal**\n```"
        page.replace(code)
        page.restore(false, code.indexOf("literal"), true)
        check(field().text.toString() == code)
        val fence = "```mermaid\n"
        page.replace(fence)
        page.restore(false, fence.length, true)
        field().append("A[**literal**]")
        check(field().text.toString() == fence + "A[**literal**]")
    }

    private fun typedStars(context: ContextThemeWrapper) {
        var source = ""
        val page = MarkdownEditor(context, "") { source = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun type(value: String) = check(field().onCreateInputConnection(EditorInfo())!!.commitText(value, 1))
        fun style(i: Int) = field().text.getSpans(i, i + 1, StyleSpan::class.java).single().style

        type("*")
        type("🌊word")
        check(source == "*🌊word" && field().text.toString() == source)
        type("*")
        check(source == "**🌊word**" && page.caret == source.length)
        check(field().text.toString() == "🌊word" && style(2) == Typeface.BOLD)
        type("!")
        check(source == "**🌊word**!")
        type("\n")
        check(source == "**🌊word**!\n" && page.caret == source.length)

        // Preserve GFM in clipboard contents, even a single closing star.
        page.replace("")
        field().insertMarkdown("*old* *paste")
        field().insertMarkdown("*")
        check(source == "*old* *paste*" && style(0) == Typeface.ITALIC && style(4) == Typeface.ITALIC)
        type(" *typed")
        type("*")
        check(source == "*old* *paste* **typed**" && style(10) == Typeface.BOLD)

        page.switchMode()
        field().selectAll()
        type("*source")
        type("*")
        check(source == "*source*" && field().text.toString() == source)
        page.restore(false, source.length, true)
        check(field().text.toString() == "source" && style(0) == Typeface.ITALIC)
        val code = "```text\n*literal\n```"
        page.replace(code)
        page.restore(false, code.indexOf("\n```"), true)
        type("*")
        check(source == "```text\n*literal*\n```" && field().text.toString() == source)

        val checklist = "- [x] *task\n- [ ] Next"
        page.replace(checklist)
        page.restore(false, checklist.indexOf('\n'), true)
        type("*")
        check(source == "- [x] **task**\n- [ ] Next" && style(0) == Typeface.BOLD)
        check(field().struck())
        type("\n")
        check(source == "- [x] **task**\n- [ ] \n- [ ] Next" && field().text.isEmpty())
        check(!field().struck())
    }

    private fun TextView.struck() = paintFlags and Paint.STRIKE_THRU_TEXT_FLAG != 0

    private fun checkedTasks(context: ContextThemeWrapper) {
        val initial = "- [x] **Pack** ~~coat~~\n- [ ] Next"
        var source = initial
        val page = MarkdownEditor(context, initial) { source = it }
        fun label(value: String) = page.descendants().filterIsInstance<TextView>().single { it.text.toString() == value }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun toggle() = check(page.descendants().filterIsInstance<CheckBox>().first().performClick())

        check(label("Pack coat").struck() && !label("Next").struck())
        toggle()
        check(!label("Pack coat").struck() && source == initial.replace("[x]", "[ ]"))
        toggle()
        check(label("Pack coat").struck() && source == initial)
        check(label("Pack coat").performClick())
        val active = field()
        check(active.struck())
        active.setSelection(active.length())
        toggle()
        check(field() === active && !active.struck() && active.selectionEnd == active.length())
        check(active.text.getSpans(0, 4, StyleSpan::class.java).single().style == Typeface.BOLD)
        check(active.text.getSpans(5, 9, StrikethroughSpan::class.java).size == 1)
        toggle()
        check(active.struck() && !label("Next").struck() && source == initial)
        page.switchMode()
        check(!field().struck() && field().text.toString() == initial)
    }

    private fun retypeHeading(context: ContextThemeWrapper) {
        var source = "#### **Title**"
        val page = MarkdownEditor(context, source) { source = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun type(keys: String) = check(field().onCreateInputConnection(EditorInfo())!!.commitText(keys, 1))
        fun heading(level: Int) {
            check(source == "#".repeat(level) + " **Title**") { source }
            check(field().text.toString() == "Title" && field().selectionEnd == 0)
            check(page.caret == level + 1)
        }
        page.restore(false, 5, true)
        type("#")
        heading(1)
        type("#")
        heading(2)
        type(" ")
        heading(2)
        type("### ")
        heading(3)
        type("#")
        heading(1)
        type("######")
        heading(6)
        field().setSelection(2)
        field().setSelection(0)
        type("#")
        heading(1)
        type("New ")
        check(source == "# New **Title**")
        field().setSelection(0)
        field().insertMarkdown("#")
        check(source == "# #New **Title**")
        page.switchMode()
        field().setSelection(0)
        type("#")
        check(source == "## #New **Title**" && field().text.toString() == source)

        page.replace("- [ ] # Task")
        page.restore(false, 6, true)
        type("#")
        check(source == "- [ ] ## Task" && field().text.toString() == "## Task")
    }

    private fun codeFences(context: ContextThemeWrapper) {
        var source = ""
        val page = MarkdownEditor(context, "") { source = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun type(text: String) {
            val ime = checkNotNull(field().onCreateInputConnection(EditorInfo()))
            for (c in text) check(ime.commitText(c.toString(), 1))
        }
        for (raw in listOf(false, true)) for (opener in listOf("```python", "~~~typescript")) {
            page.replace("")
            page.restore(raw, 0, true)
            type(opener + "\n")
            val fence = opener.take(3)
            check(source == "$opener\n\n$fence" && page.caret == opener.length + 1) { source }
            type("*literal*\n")
            check(source == "$opener\n*literal*\n\n$fence" && field().text.toString() == source)
            check(page.caret == source.indexOf("\n$fence"))
            // Enter on an already paired opener inserts just one line.
            page.restore(raw, opener.length, true)
            type("\n")
            check(source == "$opener\n\n*literal*\n\n$fence" && page.caret == opener.length + 1)
        }
    }

    private fun newlines(context: ContextThemeWrapper) {
        var text = ""
        val page = MarkdownEditor(context, "") { text = it }
        fun edit(source: String, cursor: Int) {
            text = source
            page.replace(source)
            page.restore(false, cursor, true)
        }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun gaps() = page.descendants().filter { it.contentDescription == "Edit blank line" }
        fun enter() = check(field().onKeyDown(KeyEvent.KEYCODE_ENTER,
            KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_ENTER)))
        fun imeEnter() = check(field().onCreateInputConnection(EditorInfo())!!.commitText("\n", 1))

        val windows = JSONObject().put("Text", "First\r\n\r\nNext").put("Revision", "original").forEditing()
        check(windows.getString("Text") == "First\n\nNext" && windows.getString("Revision") == "original")
        edit(windows.getString("Text"), 5)
        field().insertMarkdown("\r\nMiddle")
        check(text == "First\nMiddle\n\nNext" && page.caret == 12)
        imeEnter()
        check(text == "First\nMiddle\n\n\nNext" && page.caret == 13)

        for (next in listOf("Second", "# Heading", "| A | B |\n| --- | --- |\n| 1 | 2 |")) {
            edit("First\n\n$next", 5)
            enter()
            imeEnter()
            check(text == "First\n\n\n\n$next" && page.caret == 7)
            page.finishBlock()
            val lines = gaps().single() as TextView
            check(lines.text.toString() == "\n\n" && lines.performClick())
            check(page.caret == 6 && field().text.isEmpty())
            field().append("Added")
            check(text == "First\nAdded\n\n\n$next")
            page.finishBlock()
            check(page.descendants().filterIsInstance<TextView>().any { it.text.toString() == "First\nAdded" })
        }
        edit("One\nTwo", 4)
        imeEnter()
        check(text == "One\n\nTwo" && page.caret == 5)
        page.finishBlock()
        check((gaps().single() as TextView).text.isEmpty())
        page.restore(false, 5, true)
        enter()
        check(text == "One\n\n\nTwo" && page.caret == 6)
        field().insertMarkdown("New ")
        check(text == "One\n\n\nNew Two")

        edit("**abcd**\n\n_Last_", 4)
        imeEnter()
        check(text == "**ab**\n**cd**\n\n_Last_" && field().selectionStart == 3)
        enter()
        check(text == "**ab**\n\n**cd**\n\n_Last_" && field().selectionStart == 4)
        check(field().text.getSpans(0, field().length(), StyleSpan::class.java).size == 2)

        page.replace("\n\nFirst\n\n")
        check(gaps().count() == 2 && gaps().first().performClick())
        field().append("Start")
        page.finishBlock()
        check(gaps().count() == 2 && gaps().last().performClick())
        field().append("End")
        check(text == "Start\n\nFirst\nEnd\n")

        val table = "| A | B |\n| --- | --- |\n| 1 | 2 |"
        edit(table, 0)
        imeEnter()
        check(text == "\n$table" && page.caret == 1)
        field().insertMarkdown("Line")
        check(text == "\nLine\n\n$table")

        // Formatting an empty insertion point above a table must not turn
        // its header into a task. Keep the next block independently editable.
        for (breaks in 0..1) {
            edit(table, 0)
            repeat(breaks) { imeEnter() }
            check(page.toolbar.descendants().single { it.contentDescription == "Checklist" }.performClick())
            field().append("Ahead")
            check(text == "\n".repeat(breaks) + "- [ ] Ahead\n\n$table") { text }
            check(page.descendants().filterIsInstance<TableLayout>().single().childCount == 2)
        }

        edit("Next", 0)
        val keyboard = checkNotNull(field().onCreateInputConnection(EditorInfo()))
        check(keyboard.setComposingText("First", 1))
        check(keyboard.commitText("\n", 1))
        check(keyboard.commitText("Second ", 1))
        check(text == "First\nSecond Next")

        // Appending a paragraph must leave the previous block's end in place.
        // The same position is the cut point when removing a preceding image.
        page.replace("First")
        check(page.descendants().single { it.contentDescription == "Add a paragraph" }.performClick())
        field().append("Last")
        val first = page.descendants().filterIsInstance<TextView>().single { it.text.toString() == "First" }
        first.measure(View.MeasureSpec.makeMeasureSpec(512, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED))
        first.layout(0, 0, first.measuredWidth, first.measuredHeight)
        val release = MotionEvent.obtain(0, 0, MotionEvent.ACTION_UP, 500f, 1f, 0)
        first.dispatchTouchEvent(release)
        release.recycle()
        check(first.performClick())
        check(field().text.toString() == "First" && page.caret == 5) { "Unexpected caret ${page.caret}: $text" }
        enter()
        check(text == "First\n\n\nLast")
    }

    private fun formatting(context: ContextThemeWrapper) {
        var text = ""
        val page = MarkdownEditor(context, "") { text = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        fun tool(label: String) = check(page.toolbar.descendants().first { it.contentDescription == label }.performClick())
        fun enter() = check(field().onKeyDown(KeyEvent.KEYCODE_ENTER,
            KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_ENTER)))
        check(page.toolbar.descendants().filter { it.isClickable }.map { it.contentDescription }.toList() ==
            listOf("Checklist", "Insert table"))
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
        field().append("**Trip**")
        check(field().text.toString() == "Trip")
        check(text == "- [x] Pack\n\n**Trip**")
        check(JSONArray(Mobile.parse(text)).getJSONObject(1).getString("Kind") == "paragraph")
        tool("Insert table")
        fun grid() = page.descendants().filterIsInstance<TableLayout>().single()
        check(grid().childCount == 2 && field().text.isEmpty())
        val keyboard = checkNotNull(field().onCreateInputConnection(EditorInfo()))
        for (c in "*Day*") check(keyboard.commitText(c.toString(), 1))
        check(field().text.toString() == "Day")
        check("**Day**" in text)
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
        check(text.contains("**Day** | Plan") && text.contains("Tea \\| coffee") && text.endsWith("\n\nAfter"))
        page.finishBlock()
        check(grid().childCount == 3)
    }

    private fun conflictResolution(client: Client) {
        val initial = JSONObject(client.create("plans")).put("Title", "Plans")
        val original = client.save(initial.toString())
        val first = JSONObject(client.save(JSONObject(original).put("Text", "First version").toString()))
        // A device can see two different versions with matching timestamps.
        // The JSON bridge must preserve the revision of the draft it edited.
        val stale = JSONObject(original).put("Updated", first.getLong("Updated"))
        check(stale.getString("Revision") != first.getString("Revision"))
        val second = JSONObject(client.save(stale.put("Text", "Second version").toString()))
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
            val notes = entries.filter { it.name.startsWith("notes/") && it.name.endsWith(".md") }
            check(entries.size == 6 && notes.size == 5)
            val image = requireNotNull(zip.getEntry("notes/$WELCOME_IMAGE"))
            val png = zip.getInputStream(image).use { it.readBytes() }
            check(decodePicture(png, 1_000_000).width > 0)
            check(!png.contentEquals(File(folder, image.name).readBytes()))
            val files = notes.map { entry -> zip.getInputStream(entry).bufferedReader().use { it.readText() } }
            check(files.any { it.endsWith("First version") && "\"Trashed\":true" in it })
            check(files.any { it.endsWith("Older note") && "\"Archived\":true" in it })
            check(files.any { "Simple text" in it } && files.none { PASSWORD in it || "\"Revision\":" in it })
        }
        // A closed destination must propagate its write error across the binding.
        check(runCatching { client.exportTo(stream) { _, _ -> } }.isFailure)
        check(client.settings() == settings)
    }

    private fun zoom(context: ContextThemeWrapper, preview: Bitmap) {
        val frame = context.zoomViewer("Picture") { error("Detached view must not fetch data") }
        val image = frame.descendants().filterIsInstance<ImageView>().single()
        image.setImageBitmap(preview)
        frame.measure(View.MeasureSpec.makeMeasureSpec(800, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(480, View.MeasureSpec.EXACTLY))
        frame.layout(0, 0, 800, 480)
        val time = SystemClock.uptimeMillis()
        fun touch(action: Int, x: Float, delay: Long = 0) {
            val event = MotionEvent.obtain(time + delay, time + delay, action, x, 240f, 0)
            frame.dispatchTouchEvent(event)
            event.recycle()
        }
        touch(MotionEvent.ACTION_DOWN, 400f)
        touch(MotionEvent.ACTION_UP, 400f)
        check(image.scaleX == 2f && image.scaleY == 2f)
        touch(MotionEvent.ACTION_DOWN, 400f, 100)
        touch(MotionEvent.ACTION_UP, 400f, 100)
        check(image.scaleX == 2f && image.scaleY == 2f)
        touch(MotionEvent.ACTION_DOWN, 400f, 600)
        touch(MotionEvent.ACTION_MOVE, 200f, 600)
        touch(MotionEvent.ACTION_UP, 200f, 600)
        check(image.translationX < 0f)
        frame.performClick()
        check(image.scaleX == 1f && image.translationX == 0f)
    }

    private fun pictures(client: Client, folder: File) {
        val data = ByteArrayOutputStream().use { out ->
            val bitmap = Bitmap.createBitmap(80, 40, Bitmap.Config.ARGB_8888)
            bitmap.eraseColor(Color.BLUE)
            check(bitmap.compress(Bitmap.CompressFormat.PNG, 100, out))
            out.toByteArray()
        }
        val path = client.addImage(data)
        check(path.startsWith("images/") && path.endsWith(".png"))
        check(!File(folder, "notes/$path").readBytes().contentEquals(data))
        val preview = decodePicture(client.thumbnail(path), 1_000_000)
        check(preview.width == 80 && preview.height == 40)
        val sampled = decodePicture(client.image(path), 800)
        check(sampled.width == 40 && sampled.height == 20)
        check(runCatching { client.image("../vault") }.isFailure)
        val example = "```mermaid\nflowchart LR\n    A[Plan] --> B[Do]\n```"
        val diagram = JSONArray(Mobile.parse(example)).getJSONObject(0)
        check(diagram.getString("Kind") == "mermaid")
        val code = diagram.getJSONArray("Runs").getJSONObject(0).getString("Text")
        check(decodePicture(Mobile.diagram(code), 1_000_000).width > 0)
        check(runCatching { Mobile.diagram("") }.isFailure)

        var failure: Throwable? = null
        var text = "🌊"
        runOnMainSync {
            failure = runCatching {
                val themed = ContextThemeWrapper(targetContext, R.style.AppTheme)
                zoom(themed, preview)
                val page = MarkdownEditor(themed, text, client) { text = it }
                page.insertImages(listOf(path), page.insertionPoint)
                check(text.startsWith("🌊\n\n![") && path in text)
                val resized = JSONObject(Mobile.resizeImage(text, text.indexOf("![").toLong(), 50L))
                text = resized.getString("Text")
                page.replace(text)
                val row = page.descendants().single { it.contentDescription == "View image" }
                val image = row.descendants().filterIsInstance<ImageView>().single()
                image.setImageBitmap(preview)
                row.measure(View.MeasureSpec.makeMeasureSpec(1024, View.MeasureSpec.EXACTLY),
                    View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED))
                check(row.isClickable && image.measuredWidth == 512 && image.measuredHeight == 256)
                text += "\n\n" + example
                page.replace(text)
                fun diagramView() = page.descendants().single { it.contentDescription == "View Mermaid diagram" }
                check(diagramView().isClickable)
                page.restore(false, text.indexOf(code), true)
                val field = page.descendants().filterIsInstance<MarkdownInput>().single()
                check(code in field.text)
                field.setText(field.text.toString().replace("Plan", "Design"))
                page.finishBlock()
                check("Design" in text && diagramView().isClickable)
            }.exceptionOrNull()
        }
        failure?.let { throw it }
        val saved = JSONObject(client.save(JSONObject(client.create("pictures")).put("Text", text).toString()))
        // Android may recreate the app while a document picker is visible.
        // Only an opaque revision and the UTF-16 position should survive.
        val state = Bundle()
        ImageTarget(saved, 2).saveState(state, saved)
        check(state.keySet() == setOf("imageOffset", "imageRevision"))
        check(state.getString("imageRevision") == saved.getString("Revision"))
        val reopened = JSONObject(client.note("All notes", saved.getString("ID")))
        val target = checkNotNull(ImageTarget.restore(state, reopened))
        check(target.offset == 2 && target.matches(reopened))
        reopened.put("Text", "Edited while loading")
        check(!target.matches(reopened))
        reopened.put("Revision", "changed-with-same-timestamp")
        check(ImageTarget.restore(state, reopened) == null)
        val empty = JSONObject(client.create(""))
        val blankState = Bundle()
        ImageTarget(empty, 0).saveState(blankState, empty)
        check(ImageTarget.restore(blankState, JSONObject(client.create("")))?.offset == 0)
        val archive = File(folder, "images.zip")
        archive.outputStream().use { out -> client.exportTo(out) { _, _ -> } }
        ZipFile(archive).use { zip ->
            val image = requireNotNull(zip.getEntry("notes/$path"))
            check(zip.getInputStream(image).use { it.readBytes() }.contentEquals(data))
            val md = requireNotNull(zip.getEntry("notes/" + saved.getString("ID") + ".md"))
            check(zip.getInputStream(md).bufferedReader().use { it.readText() }.endsWith(text))
        }
    }

    private fun welcome(client: Client) {
        val source = JSONArray(client.list("All notes", "")).getJSONObject(0).getString("Text")
        check(WELCOME_IMAGE in source)
        val blocks = JSONArray(Mobile.parse(source))
        val diagram = (0 until blocks.length()).map(blocks::getJSONObject).first { it.getString("Kind") == "mermaid" }
        val code = diagram.getJSONArray("Runs").getJSONObject(0).getString("Text")
        check(decodePicture(client.thumbnail(WELCOME_IMAGE), 1_000_000).width > 0)
        check(decodePicture(Mobile.diagram(code), 1_000_000).width > 0)
        var failure: Throwable? = null
        runOnMainSync {
            failure = runCatching {
                val page = MarkdownEditor(ContextThemeWrapper(targetContext, R.style.AppTheme), source, client) {}
                for (action in listOf("View image", "View Mermaid diagram")) {
                    check(page.descendants().any { it.contentDescription == action && it.isClickable })
                }
            }.exceptionOrNull()
        }
        failure?.let { throw it }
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
                    inlineEditing(themed)
                    typedStars(themed)
                    checkedTasks(themed)
                    retypeHeading(themed)
                    codeFences(themed)
                    newlines(themed)
                    formatting(themed)
                    val page = MarkdownEditor(themed, source) { edited = it }
                    check(!page.markdown)
                    fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
                    fun click(text: String) = page.descendants().filterIsInstance<TextView>()
                        .first { it.text.toString() == text }.performClick()
                    check(page.descendants().any { it is TableLayout && it.childCount == 2 })
                    check(click("Test"))
                    check(field().text.toString() == "Test" && field().selectionStart == 0 &&
                        page.caret == source.indexOf("Test"))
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
                welcome(client)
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
                        check(entries.size == 4 && zip.getEntry("notes/vault") != null)
                        check(entries.count { it.name.startsWith("notes/") && it.name.endsWith(".md") } == 2)
                        val image = requireNotNull(zip.getEntry("notes/$WELCOME_IMAGE"))
                        check(zip.getInputStream(image).use { it.readBytes() }.contentEquals(File(folder, image.name).readBytes()))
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
                pictures(reopened, folder)
            } finally {
                reopened.close()
            }
            savedUnlock(folder, uploader)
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
