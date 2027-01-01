package app.densenotes

import android.app.Activity
import android.app.Instrumentation
import android.content.ContextWrapper
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.security.keystore.KeyInfo
import android.text.InputType
import android.text.Spanned
import android.text.style.ReplacementSpan
import android.text.method.PasswordTransformationMethod
import android.text.style.StrikethroughSpan
import android.text.style.StyleSpan
import android.text.style.TypefaceSpan
import android.view.ContextThemeWrapper
import android.view.InputDevice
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
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileNotFoundException
import java.io.InputStream
import java.nio.file.Files
import java.security.KeyStore
import java.util.UUID
import java.util.zip.ZipFile
import javax.crypto.SecretKey
import javax.crypto.SecretKeyFactory

private const val PASSWORD = "dense-fixture-42"
private const val WELCOME_IMAGE = "images/9551c555-9ed6-4dec-a0f6-9c994ca4b672.png"

// Platform instrumentation with its own notebook. Existing notes and configuration stay untouched.
class SmokeTest : Instrumentation() {
    private lateinit var params: Bundle

    override fun onCreate(arguments: Bundle?) {
        params = arguments ?: Bundle()
        start()
    }

    override fun onStart() {
        val focus = params.getString("focus")
        val result = Bundle().apply {
            putString("class", SmokeTest::class.java.name)
            putString("test", when (focus) {
                "scroll" -> "editorScroll"
                "navigation" -> "navigation"
                "setup" -> "firstRun"
                "lists" -> "listTools"
                else -> "offlineMarkdown"
            })
            putInt("numtests", 1)
            putInt("current", 1)
        }
        sendStatus(1, result)
        val failure = runCatching {
            if (focus == "setup") return@runCatching ui { firstRun(ContextThemeWrapper(targetContext, R.style.AppTheme)) }
            if (focus == "lists") return@runCatching ui {
                listTools(ContextThemeWrapper(targetContext, R.style.AppTheme))
            }
            if (focus == "navigation") return@runCatching navigationChecks(PASSWORD)
            editorScrollChecks()
            if (focus == "scroll") return@runCatching
            navigationChecks(PASSWORD)
            editorInputChecks()
            selectAllChecks()
            pictureViewerChecks()
            conflictPickerChecks()
            offlineMarkdown()
            if (params.getString("ssh") == "on") roundTrip()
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
        val client = Mobile.open(folder.absolutePath, PASSWORD.toByteArray(), true)
        try {
            val file = File(targetContext.filesDir, "smoke-key")
            val key = try {
                readSSHKey(file.inputStream()).consume(client::importKey)
            } finally {
                check(file.delete())
            }
            val port = requireNotNull(params.getString("port")).toInt()
            ui {
                val settings = JSONObject(client.settings()).put("KeyPath", key)
                val context = ContextThemeWrapper(targetContext, R.style.AppTheme)
                val fields = GitFields(context, settings, true, {}, {})
                val screen = fields.setupScreen({ client.configure(fields.draft().toString()) }, { error("Skipped Git") })
                screen.descendants().filterIsInstance<EditText>().first()
                    .setText("ssh://git@127.0.0.1:${port}/notes.git")
                screen.descendants().filterIsInstance<TextView>()
                    .single { it.text.toString() == "Save and continue" }.performClick()
            }
            awaitSync(client)
            val notes = JSONArray(client.list("All notes", "Cross device"))
            val note = (0 until notes.length()).map(notes::getJSONObject).single { it.getString("Title") == "Cross device" }
            check(note.getString("Text") == "- [ ] From desktop")
            val id = note.getString("ID")
            val checked = client.save(note.put("Text", "- [x] From desktop").toString())
            val prior = JSONArray(client.versions(id)).getJSONObject(0)
            check(prior.getString("Text") == "- [ ] From desktop")
            val restored = client.restoreVersion(checked, prior.getString("Revision"))
            check(JSONObject(restored).getString("Text") == prior.getString("Text"))
            check(runCatching { client.restoreVersion(checked, prior.getString("Revision")) }.isFailure)
            client.restoreVersion(restored, JSONObject(checked).getString("Revision"))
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

    private fun firstRun(context: ContextThemeWrapper) {
        passwordFields(context)
        val settings = JSONObject().put("Repository", "").put("Branch", "main").put("KeyPath", "")
        var imported = false
        var saved = false
        var skipped = false
        val fields = GitFields(context, settings, true, { imported = true }, { imported = false })
        val screen = fields.setupScreen({ saved = true }, { skipped = true })
        fun click(label: String) {
            check(screen.descendants().filterIsInstance<TextView>()
                .single { it.text.toString() == label }.performClick())
        }
        val (repo, branch) = screen.descendants().filterIsInstance<EditText>().toList()
        check(repo.text.isEmpty() && branch.text.toString() == "main")
        click("Save and continue")
        check(!saved && !skipped && repo.error != null)
        click("Import SSH key")
        check(imported)
        fields.keyImported(true)
        click("Remove")
        check(!imported)
        repo.setText("git@host:owner/notes.git")
        branch.setText("work")
        click("Save and continue")
        check(saved && !skipped)
        val draft = fields.draft()
        check(draft.getString("Repository") == repo.text.toString() && draft.getString("Branch") == "work")
        val restored = GitFields(context, draft, true, {}, {}).setupScreen({ error("Unexpected save") }, { skipped = true })
        val restoredInputs = restored.descendants().filterIsInstance<EditText>().map { it.text.toString() }.toList()
        check(restoredInputs == listOf(repo.text.toString(), "work"))
        restored.descendants().filterIsInstance<TextView>()
            .single { it.text.toString() == "Skip for now" }.performClick()
        check(skipped)
    }

    private fun passwordFields(context: ContextThemeWrapper) {
        for (setup in listOf(false, true)) {
            var submitted: SecretString? = null
            val form = Unlock(context, setup) { submitted = it }
            val labels = form.descendants().filterIsInstance<TextView>().map { it.text.toString() }.toList()
            check(labels.any { "automatically" in it } && labels.none { "forget" in it.lowercase() })
            check((if (setup) "Create notebook" else "Unlock") in labels)
            if (setup) check(labels.any { "password manager" in it } && labels.any { "encrypt" in it })
            val fields = form.descendants().filterIsInstance<EditText>().toList()
            check(fields.size == if (setup) 2 else 1)
            for (field in fields) {
                check(field.inputType and InputType.TYPE_MASK_VARIATION == InputType.TYPE_TEXT_VARIATION_PASSWORD)
                check(field.transformationMethod is PasswordTransformationMethod)
                // Android 15 adds passwordAuto independently of the app's hint.
                val hints = field.autofillHints.orEmpty().filterNot { it == "passwordAuto" }
                check(hints == listOf(if (setup) "newPassword" else "password")) { "Unexpected hints: $hints" }
                check(!field.isSaveEnabled && field.importantForAutofill == View.IMPORTANT_FOR_AUTOFILL_YES)
            }
            val password = "  密碼 🔐 $PASSWORD "
            if (setup) {
                val (primary, confirmation) = fields
                primary.setText(PASSWORD)
                check(confirmation.text.isEmpty())
                primary.autofill(AutofillValue.forText(password))
                check(confirmation.text.toString() == password)
                confirmation.setText("different password")
                primary.autofill(AutofillValue.forText(PASSWORD))
                check(confirmation.text.toString() == "different password")
                confirmation.onEditorAction(EditorInfo.IME_ACTION_DONE)
                check(submitted == null)
                form.clearSecrets()

                confirmation.autofill(AutofillValue.forText(PASSWORD))
                check(fields.all { it.text.toString() == PASSWORD && it.isEnabled })
                check(submitted == null && !form.creating)
                form.clearSecrets()
                primary.autofill(AutofillValue.forText(PASSWORD))
            }
            fields.first().autofill(AutofillValue.forText(password))
            check(fields.all { it.autofillValue?.textValue?.toString() == password })
            check(submitted == null && !form.creating)
            if (setup) {
                form.descendants().filterIsInstance<TextView>()
                    .single { it.text.toString() == "Create notebook" }.performClick()
            } else {
                fields.last().onEditorAction(EditorInfo.IME_ACTION_DONE)
            }
            val secret = checkNotNull(submitted)
            check(secret.toString() == "[REDACTED]" && form.creating == setup)
            val bytes = secret.consume { it.also { check(it.contentEquals(password.toByteArray())) } }
            check(bytes.all { it == 0.toByte() })
            form.commitAutofill()
            check(!form.creating)
            check(fields.all { it.isEnabled && it.text.isEmpty() })

            fields.forEach { it.setText(password) }
            fields.last().onEditorAction(EditorInfo.IME_ACTION_DONE)
            val queued = checkNotNull(submitted)
            check(queued !== secret)
            form.clearSecrets()
            check(fields.all { it.text.isEmpty() })
            check(runCatching { queued.consume {} }.isFailure)
            fields.forEach { it.onTextContextMenuItem(android.R.id.undo) }
            check(fields.all { it.text.isEmpty() })
        }
    }

    private fun secretCleanup() {
        val cancelled = PASSWORD.toByteArray()
        SecretString(cancelled).close()
        check(cancelled.all { it == 0.toByte() })
        val failed = PASSWORD.toByteArray()
        check(runCatching { SecretString(failed).consume { error("cancelled") } }.isFailure)
        check(failed.all { it == 0.toByte() })
        for (limit in listOf(0, 65536, 65537)) {
            lateinit var scratch: ByteArray
            val input = object : InputStream() {
                override fun read(): Int = error("unexpected scalar read")
                override fun read(data: ByteArray, offset: Int, length: Int): Int {
                    if (offset > 0) return -1
                    scratch = data
                    data.fill(42)
                    if (limit == 0) throw FileNotFoundException("simulated read error")
                    return limit
                }
            }
            val result = runCatching { readSSHKey(input) }
            check(scratch.all { it == 0.toByte() })
            if (limit == 65536) result.getOrThrow().consume { check(it.size == limit && it.all { b -> b == 42.toByte() }) }
            else check(result.isFailure)
        }
    }

    private fun unencryptedNote(folder: File): File {
        val id = UUID.randomUUID()
        return File(folder, "notes/$id.md").apply {
            writeText("---\n{\"ID\":\"$id\"}\n---\nPrivate fixture")
        }
    }

    private fun encryptedSetup(folder: File) {
        val dir = folder.absolutePath
        check(Mobile.needsSetup(dir))
        val notes = File(folder, "notes")
        check(notes.mkdir() && Mobile.needsSetup(dir))
        val file = unencryptedNote(folder)
        val original = file.readBytes()
        check(runCatching { Mobile.needsSetup(dir) }.isFailure)
        for (setup in listOf(true, false)) {
            val input = PASSWORD.toByteArray()
            check(runCatching { Mobile.open(dir, input, setup).close() }.isFailure)
            check(input.all { it == 0.toByte() })
            check(notes.listFiles()?.single() == file && file.readBytes().contentEquals(original))
        }
        check(file.delete() && Mobile.needsSetup(dir))
    }

    private fun savedUnlock(folder: File) {
        val dir = folder.absolutePath
        val alias = "test-unlock-" + UUID.randomUUID()
        val local = DeviceUnlock(targetContext, alias)
        val wrapped = File(targetContext.noBackupFilesDir, alias)
        val record = File(folder, "device.unlock")
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        fun withPassword(block: (Client) -> Unit) {
            val client = Mobile.open(dir, PASSWORD.toByteArray(), false)
            try {
                block(client)
            } finally {
                client.close()
            }
        }
        try {
            check(Mobile.deviceID(dir).isNotBlank() && local.openIfSaved(dir) == null)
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
            // Reject a stray plaintext note without discarding a working device key.
            val stray = unencryptedNote(folder)
            check(local.openIfSaved(dir) == null)
            check(stray.readText().endsWith("Private fixture") && stray.delete())
            val reopened = checkNotNull(DeviceUnlock(targetContext, alias).openIfSaved(dir))
            try {
                check("Simple text" in reopened.list("#test", "Offline check"))
            } finally {
                reopened.close()
            }
            wrapped.writeBytes(saved.clone().apply { this[lastIndex] = (last().toInt() xor 1).toByte() })
            check(local.openIfSaved(dir) == null)
            withPassword { client ->
                check(local.remember(dir, client))
                local.forget(client)
                check(!wrapped.exists() && !record.exists() && !store.containsAlias(alias))
                check("Simple text" in client.list("#test", "Offline check"))
            }
            check(local.openIfSaved(dir) == null)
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
        check(source == "#### #**Title**" && field().text.toString() == "#Title")
        type("#")
        check(source == "#### ##**Title**" && field().selectionEnd == 2)
        type(" ")
        heading(2)
        type("### ")
        heading(3)
        type("###### ")
        heading(6)
        type("#tag")
        check(source == "###### #tag**Title**" && field().text.toString() == "#tagTitle")
        field().setSelection(0, 4)
        type("# ")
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

        page.replace("### ##abcd")
        page.restore(false, 4, true)
        field().setSelection(2, 4)
        type(" ")
        check(source == "### ## cd")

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
        fun backspace() = check(field().onCreateInputConnection(EditorInfo())!!.deleteSurroundingText(1, 0))

        for ((marker, next) in listOf("*" to "* ", "-" to "- ", "+ " to "+ ",
            "1." to "2. ", "9) " to "10) ", "- [ ] " to "- [ ] ", "* [X]" to "* [ ] ")) {
            edit("", 0)
            val input = field()
            val ime = input.onCreateInputConnection(EditorInfo())!!
            for (c in marker) check(ime.commitText(c.toString(), 1))
            check(ime.commitText("\n", 1))
            check(text == "$marker\n$next" && page.caret == text.length) { text }
            check(field() === input && input.text.isEmpty())
            check(ime.commitText("Tea", 1))
            check(text == "$marker\n${next}Tea") { text }
            edit("$marker\n$next", marker.length + 1 + next.length)
            enter()
            check(text == "$marker\n\n" && page.caret == text.length) { text }
        }
        edit("-\n- Tea", 1)
        field().append("Milk")
        check(text == "- Milk\n- Tea" && page.caret == 6) { text }
        edit("*", 1)
        page.restore(true, 1, true)
        imeEnter()
        check(text.isEmpty())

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

        edit("# **🌱abcd**", 8)
        imeEnter()
        check(text == "# **🌱ab**\n**cd**")
        backspace()
        check(text == "# **🌱abcd**" && page.caret == 8 && field().selectionStart == 4)

        edit("- [x] A\n- [ ] B", 14)
        for (expected in listOf("- [x] A\n\nB", "- [x] A\nB", "- [x] AB", "- [x] B", "B")) {
            backspace()
            check(text == expected && page.caret == expected.lastIndex) { text }
        }

        page.replace("\n\nFirst\n\n")
        check(gaps().count() == 2 && gaps().first().performClick())
        field().append("Start")
        page.finishBlock()
        check(gaps().count() == 2 && gaps().last().performClick())
        field().append("End")
        check(text == "Start\n\nFirst\nEnd\n")

        val table = "| A | B |\n| --- | --- |\n| 1 | 2 |"
        for (before in listOf("$table\n\n", "~~~\ncode\n~~~\n", "![Photo]($WELCOME_IMAGE)\n")) {
            edit(before + "Next", before.length)
            backspace()
            check(text == before + "Next" && page.caret == before.length)
        }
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

        for (ending in listOf("", "\n")) {
            page.replace("First$ending")
            check(page.descendants().single { it.contentDescription == "Add a paragraph" }.performClick())
            backspace()
            check(page.noteText == "First" && field().text.toString() == "First" && page.caret == 5)
            backspace()
            check(text == "Firs")
        }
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
                boxes.first().performClick()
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

    private fun selection(context: ContextThemeWrapper) {
        var source = "A **bold** end\n\n## Top"
        val page = MarkdownEditor(context, source) { source = it }
        fun field() = page.descendants().filterIsInstance<MarkdownInput>().single()
        val rendered = page.descendants().filterIsInstance<TextView>().single { it.text.toString() == "A bold end" }
        page.arrange()
        val x = rendered.layout.getPrimaryHorizontal(4)
        rendered.pointer(MotionEvent.ACTION_DOWN, x, rendered.height / 2f)
        check(rendered.performLongClick())
        check(field().selectionStart == 2 && field().selectionEnd == 6)
        field().setSelection(5, 3)
        val partial = requireNotNull(field().selectedClip())
        check(partial.getItemAt(0).text == "ol" && "<strong>ol</strong>" in partial.getItemAt(0).htmlText.orEmpty())
        check(partial.description.extras?.getBoolean("android.content.extra.IS_SENSITIVE") == true)
        check(!field().copySelection(true) { false } && "**bold**" in source)
        check(field().copySelection(true) { true })
        check(source == "A **bd** end\n\n## Top") { source }
        check(field().onTextContextMenuItem(android.R.id.selectAll))
        val all = requireNotNull(field().selectedClip()).getItemAt(0)
        check("<strong>bd</strong>" in all.htmlText.orEmpty() && "<h2>Top</h2>" in all.htmlText.orEmpty())
        check(field().onCreateInputConnection(EditorInfo())!!.commitText("New", 1))
        check(source == "New")
        page.replace("**first**\n\nlast")
        page.restore(true, 0, true)
        field().selectAll()
        val raw = requireNotNull(field().selectedClip()).getItemAt(0)
        check(raw.htmlText == null && raw.text == "**first**\n\nlast")
        page.restore(false, 2, true)
        check(field().onTextContextMenuItem(android.R.id.selectAll))
        check(field().onKeyDown(KeyEvent.KEYCODE_FORWARD_DEL,
            KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_FORWARD_DEL)))
        check(source.isEmpty() && field().text.isEmpty())
        page.replace("- [x] **Done**\n- [ ] Missing")
        page.restore(false, 7, true)
        field().selectAll()
        val task = requireNotNull(field().selectedClip()).getItemAt(0)
        check("<strong>Done</strong>" in task.htmlText.orEmpty() && "checkbox" in task.htmlText.orEmpty())
        check(field().onTextContextMenuItem(android.R.id.selectAll))
        page.descendants().filterIsInstance<CheckBox>().first().performClick()
        check(field().selectedClip() == null)
    }

    private fun View.arrange(width: Int = 1024) {
        measure(View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED))
        layout(0, 0, measuredWidth, measuredHeight)
    }

    private fun compactNote(context: ContextThemeWrapper) {
        val row = NoteRow(context)
        val note = JSONObject().put("Title", "Roadmap").put("Pinned", true).put("HasConflict", true)
            .put("Updated", 1780035630000L).put("Tags", JSONArray(listOf("plan", "work", "long".repeat(80))))
            .put("Text", "- [x] Done\n- [ ] Missing")
        row.bind(note)
        row.arrange(context.dp(340))
        check(row.childCount == 2)
        val first = row.getChildAt(0) as ViewGroup
        val title = first.descendants().filterIsInstance<TextView>().map { it.text.toString() }.toList()
        check(title == listOf("Roadmap", "Conflict"))
        check(first.getChildAt(0).contentDescription == "Pinned")
        val ring = first.getChildAt(first.childCount - 1)
        check(ring.visibility == View.VISIBLE && ring.contentDescription == "1 of 2 checked")
        val second = row.getChildAt(1) as TextView
        val caption = second.text as Spanned
        check(caption.getSpans(0, caption.length, ReplacementSpan::class.java).size == 3)
        check("#plan  #work" in caption && ':' in caption.toString().substringBefore('#'))
        check(second.layout.lineCount == 1 && second.layout.getEllipsisCount(0) > 0)
        val bitmap = Bitmap.createBitmap(row.width, row.height, Bitmap.Config.ARGB_8888)
        row.draw(Canvas(bitmap))
        val x = first.left + ring.left
        val y = first.top + ring.top
        check((0 until ring.width).any { bitmap.getPixel(x + it, y + ring.height / 2) == blue })
        row.bind(note.put("Text", "No snippet").put("Pinned", false).put("HasConflict", false)
            .put("Tags", JSONArray()))
        check(first.getChildAt(0).contentDescription == null && first.getChildAt(2).visibility == View.GONE)
        check(ring.visibility == View.GONE && ring.contentDescription == null)
        check('#' !in second.text && "No snippet" !in second.text)
    }

    private fun actionSpacing(context: ContextThemeWrapper) {
        val row = context.actionRow()
        val left = context.button("OK") {}
        val right = context.icon(R.drawable.ic_more, "More") {}
        row.addView(left)
        row.addView(context.button("Hidden") {}.apply { visibility = View.GONE })
        row.addView(right)
        row.arrange()
        for (button in listOf(left, right)) {
            check(button.width >= context.dp(48) && button.height >= context.dp(48))
        }
        check(right.left - left.right == context.dp(8))
    }

    private fun View.pointer(action: Int, x: Float, y: Float, mouse: Boolean = false,
                             wheel: Float = 0f, control: Boolean = false): Boolean {
        val time = SystemClock.uptimeMillis()
        val properties = MotionEvent.PointerProperties().apply {
            id = 0
            toolType = if (mouse) MotionEvent.TOOL_TYPE_MOUSE else MotionEvent.TOOL_TYPE_FINGER
        }
        val point = MotionEvent.PointerCoords().apply {
            this.x = x
            this.y = y
            setAxisValue(MotionEvent.AXIS_VSCROLL, wheel)
        }
        val event = MotionEvent.obtain(time, time, action, 1, arrayOf(properties), arrayOf(point),
            if (control) KeyEvent.META_CTRL_ON else 0, 0, 1f, 1f, 0, 0,
            if (mouse) InputDevice.SOURCE_MOUSE else InputDevice.SOURCE_TOUCHSCREEN, 0)
        return try {
            if (wheel == 0f) dispatchTouchEvent(event) else dispatchGenericMotionEvent(event)
        } finally {
            event.recycle()
        }
    }

    private fun imageGestures(context: ContextThemeWrapper, client: Client, path: String, preview: Bitmap) {
        val link = "![Image]($path \"width=50%\")"
        val original = "Before 🌊\n\n$link\n\nAfter"
        var text = original
        var edits = 0
        val page = MarkdownEditor(context, text, client) { text = it; edits++ }
        fun image(): ImagePreview {
            val picture = page.descendants().filterIsInstance<ImagePreview>().single()
            picture.setImageBitmap(preview)
            page.arrange()
            return picture
        }
        val picture = image()
        check(picture.width == 512 && picture.height == 256 && picture.left == 256)
        for (x in listOf(4f, 508f)) for (y in listOf(4f, 252f)) {
            val end = x + if (x < 256f) -128f else 128f
            picture.pointer(MotionEvent.ACTION_DOWN, x, y)
            picture.pointer(MotionEvent.ACTION_MOVE, end, y)
            page.arrange()
            check(picture.width == 768 && picture.height == 384 && edits == 0)
            picture.pointer(MotionEvent.ACTION_CANCEL, end, y)
            page.arrange()
            check(picture.width == 512 && text == original && edits == 0)
        }
        picture.pointer(MotionEvent.ACTION_DOWN, 508f, 252f)
        picture.pointer(MotionEvent.ACTION_MOVE, 636f, 252f)
        picture.pointer(MotionEvent.ACTION_UP, 636f, 252f)
        check(edits == 1 && text == original.replace("50%", "75%"))
        val resized = image()
        resized.pointer(MotionEvent.ACTION_DOWN, 300f, 180f)
        resized.pointer(MotionEvent.ACTION_MOVE, 300f, 10f)
        resized.pointer(MotionEvent.ACTION_UP, 300f, 10f)
        check(edits == 1) // ordinary vertical touch scroll
        resized.pointer(MotionEvent.ACTION_DOWN, 300f, 180f, mouse = true)
        resized.pointer(MotionEvent.ACTION_MOVE, 300f, -500f, mouse = true)
        check(edits == 1)
        resized.pointer(MotionEvent.ACTION_UP, 300f, -500f, mouse = true)
        check(edits == 2 && text.startsWith(link.replace("50%", "75%"))) { text }
        val moved = image()
        moved.pointer(MotionEvent.ACTION_DOWN, 300f, 180f)
        check(moved.performLongClick())
        moved.pointer(MotionEvent.ACTION_MOVE, 300f, 1200f)
        moved.pointer(MotionEvent.ACTION_UP, 300f, 1200f)
        check(edits == 3 && text.endsWith(link.replace("50%", "75%"))) { text }

        val cache = MediaPreview().apply { bitmap = preview }
        var zoom = 0f
        val row = context.mediaBlock("View image", 75, 1000000, { error("Preview should be reused") },
            cache = cache) { zoom = it }
        row.arrange()
        check(row.descendants().filterIsInstance<ImageView>().single().drawable != null)
        check(row.performClick() && zoom == 1f)
        check(row.pointer(MotionEvent.ACTION_SCROLL, 400f, 100f, mouse = true, wheel = 1f, control = true))
        check(zoom > 1f)
        var removed = 0
        for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) {
            check(KeyEvent(action, KeyEvent.KEYCODE_FORWARD_DEL).deleteImage { removed++ })
        }
        check(removed == 1)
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
        frame.pointer(MotionEvent.ACTION_SCROLL, 600f, 240f, mouse = true, wheel = 1f)
        check(image.scaleX == 1f)
        check(frame.pointer(MotionEvent.ACTION_SCROLL, 600f, 240f, mouse = true, wheel = 1f, control = true))
        check(image.scaleX > 1f && image.scaleX == image.scaleY && image.translationX < 0f)
        frame.pointer(MotionEvent.ACTION_SCROLL, 600f, 240f, mouse = true, wheel = -20f, control = true)
        check(image.scaleX == 1f && image.translationX == 0f)
    }

    private fun diagramClipboard(markdown: String) {
        val png = checkNotNull(Mobile.copyPNG(markdown))
        val clip = DiagramClipboard.image(targetContext, png)
        check(clip.description.hasMimeType("image/png"))
        val uri = requireNotNull(clip.getItemAt(0).uri)
        val resolver = targetContext.contentResolver
        check(resolver.getType(uri) == "image/png")
        check(resolver.openInputStream(uri)!!.use { it.readBytes() }.contentEquals(png))
        check(runCatching { resolver.openOutputStream(uri)?.close() }.isFailure)
        check(runCatching { resolver.openInputStream(uri.buildUpon().appendPath("other").build())?.close() }.isFailure)
        DiagramClipboard.copied(clip, true)
        DiagramClipboard.copied(DiagramClipboard.image(targetContext, png), false)
        check(resolver.getType(uri) == "image/png")
        DiagramClipboard.copied(android.content.ClipData.newPlainText("note", "Done"), true)
        check(runCatching { resolver.openInputStream(uri)?.close() }.isFailure)
    }

    private fun pictures(client: Client, folder: File) {
        val data = ByteArrayOutputStream().use { out ->
            val bitmap = Bitmap.createBitmap(80, 40, Bitmap.Config.ARGB_8888)
            bitmap.eraseColor(Color.BLUE)
            check(bitmap.compress(Bitmap.CompressFormat.PNG, 100, out))
            out.toByteArray()
        }
        val path = imageShareChecks(client, data)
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
        diagramClipboard(example)

        var failure: Throwable? = null
        var text = "🌊"
        runOnMainSync {
            failure = runCatching {
                val themed = ContextThemeWrapper(targetContext, R.style.AppTheme)
                zoom(themed, preview)
                imageGestures(themed, client, path, preview)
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
                fun selectAll(): android.content.ClipData.Item {
                    val input = page.descendants().filterIsInstance<MarkdownInput>().single()
                    check(input.onTextContextMenuItem(android.R.id.selectAll))
                    return requireNotNull(input.selectedClip()).getItemAt(0)
                }
                page.restore(false, 0, true)
                val html = selectAll().htmlText.orEmpty()
                check("🌊" in html && "data:image/png;base64," in html && path !in html)
                page.restore(true, 0, true)
                val sourceClip = selectAll()
                check(sourceClip.htmlText == null && sourceClip.text == text)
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
        plaintextImport(archive, saved, path)
    }

    // Import the Android export into an independent vault. Keep ownership of
    // the read-only descriptor just as the document picker does.
    private fun plaintextImport(archive: File, saved: JSONObject, path: String) {
        check("notes/<id>.md" in Mobile.importPrompt())
        val folder = Files.createTempDirectory(archive.parentFile!!.toPath(), "import-").toFile()
        val client = Mobile.open(folder.absolutePath, PASSWORD.toByteArray(), true)
        try {
            val settings = client.settings()
            val id = saved.getString("ID")
            repeat(2) {
                ParcelFileDescriptor.open(archive, ParcelFileDescriptor.MODE_READ_ONLY).use { source ->
                    var finished = false
                    val summary = client.importFrom(source) { done, total ->
                        finished = done == total && total > 0
                    }
                    check(finished && summary.isNotBlank() && source.statSize == archive.length())
                }
                check(JSONArray(client.list("#pictures", "")).length() == 1)
                check(JSONObject(client.note("All notes", id)).getString("Text") == saved.getString("Text"))
                check(JSONArray(client.list("Archived", "Older note")).length() == 1)
                check(JSONArray(client.list("Trash", "First version")).length() == 1)
            }
            check("flowchart" !in File(folder, "notes/$id.md").readText())
            check(decodePicture(client.thumbnail(path), 1_000_000).width == 80)
            check(client.settings() == settings)
        } finally {
            client.close()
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
                val themed = ContextThemeWrapper(targetContext, R.style.AppTheme)
                editorUi(themed, client)
                val page = MarkdownEditor(themed, source, client) {}
                for (action in listOf("View image", "View Mermaid diagram")) {
                    check(page.descendants().any { it.contentDescription == action && it.isClickable })
                }
            }.exceptionOrNull()
        }
        failure?.let { throw it }
    }

    private fun offlineMarkdown() {
        secretCleanup()
        val credits = Mobile.credits()
        check("Standard Notes" in credits && "Dense Analysis" in credits && "Free Software Foundation" in credits)
        targetContext.assets.open("THIRD-PARTY.txt").use { check(it.read() >= 0) }
        val folder = Files.createTempDirectory(targetContext.cacheDir.toPath(), "offline-").toFile()
        try {
            check(!Mobile.screenCaptureBlocked(folder.absolutePath))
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
                    firstRun(themed)
                    inlineEditing(themed)
                    selection(themed)
                    actionSpacing(themed)
                    compactNote(themed)
                    typedStars(themed)
                    checkedTasks(themed)
                    retypeHeading(themed)
                    codeFences(themed)
                    newlines(themed)
                    formatting(themed)
                    listTools(themed)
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
            encryptedSetup(folder)
            val input = PASSWORD.toByteArray()
            val client = Mobile.open(folder.absolutePath, input, true)
            try {
                check(input.all { it == 0.toByte() })
                welcome(client)
                val note = JSONObject(client.create("test")).put("Title", "Offline check").put("Text", edited)
                val saved = client.save(note.toString())
                val path = "notes/" + JSONObject(saved).getString("ID") + ".md"
                val disk = File(folder, path).readText()
                check("Offline check" !in disk && "Simple text" !in disk && PASSWORD !in disk)
                val settings = JSONObject(client.settings())
                check(settings.getInt("TrashDays") == 30)
                check(!settings.optBoolean("BlockScreenCapture"))
                check(runCatching { client.configure(settings.put("TrashDays", -1).toString()) }.isFailure)
                client.configure(settings.put("TrashDays", 1).put("BlockScreenCapture", true).toString())
                client.save(saved)
            } finally {
                client.close()
            }
            check(!Mobile.needsSetup(folder.absolutePath))
            // The unlock screen needs the device's choice before opening the book.
            check(Mobile.screenCaptureBlocked(folder.absolutePath))
            val wrong = "incorrect password".toByteArray()
            check(runCatching { Mobile.open(folder.absolutePath, wrong, false).close() }.isFailure)
            check(wrong.all { it == 0.toByte() })
            val reopened = Mobile.open(folder.absolutePath, PASSWORD.toByteArray(), false)
            try {
                val settings = JSONObject(reopened.settings())
                check(settings.getInt("TrashDays") == 1 && settings.getBoolean("BlockScreenCapture"))
                reopened.configure(settings.put("BlockScreenCapture", false).toString())
                check(!Mobile.screenCaptureBlocked(folder.absolutePath))
                val found = JSONArray(reopened.list("#test", "Offline check"))
                check(found.length() == 1 && found.getJSONObject(0).getString("Text") == edited)
                check(JSONObject(reopened.note("All notes", found.getJSONObject(0).getString("ID"))).getString("Text") == edited)
                conflictResolution(reopened)
                plaintextZip(reopened, folder)
                pictures(reopened, folder)
            } finally {
                reopened.close()
            }
            savedUnlock(folder)
        } finally {
            folder.deleteRecursively()
        }
    }

    private fun View.descendants(): Sequence<View> = sequence {
        yield(this@descendants)
        if (this@descendants is ViewGroup) {
            for (i in 0 until childCount) yieldAll(getChildAt(i).descendants())
        }
    }
}
