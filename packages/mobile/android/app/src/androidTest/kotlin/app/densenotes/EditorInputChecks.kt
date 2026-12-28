package app.densenotes

import android.app.Activity
import android.app.Instrumentation
import android.content.Intent
import android.content.res.Configuration
import android.os.Build
import android.os.SystemClock
import android.view.ActionMode
import android.view.InputDevice
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.Window
import android.view.WindowInsets
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.view.inputmethod.TextAttribute
import android.view.inspector.WindowInspector
import android.widget.CheckBox
import android.widget.ScrollView
import android.widget.TextView
import java.util.concurrent.FutureTask

internal fun <T> Instrumentation.ui(block: () -> T): T {
    val task = FutureTask(block)
    runOnMainSync(task)
    return task.get()
}

internal fun Window.checkCaptureBlocked(expected: Boolean) {
    val blocked = attributes.flags and WindowManager.LayoutParams.FLAG_SECURE != 0
    check(blocked == expected) { "Expected capture blocking $expected on $this" }
}

// Use an actual window and Android's normal views without touching MainActivity
// or any user data. The empty activity is declared in the debug variant only.
internal fun <T> Instrumentation.withEditorWindow(block: (Activity) -> T): T {
    val intent = Intent(targetContext, Activity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    val host = startActivitySync(intent)
    try {
        await("editor window focus") { host.hasWindowFocus() }
        return block(host)
    } finally {
        ui { host.finish() }
        waitForIdleSync()
    }
}

internal fun Instrumentation.await(description: String, checkView: () -> Boolean) {
    val start = SystemClock.uptimeMillis()
    while (!ui(checkView)) {
        check(SystemClock.uptimeMillis() - start < 10_000) { "Timed out waiting for $description" }
        SystemClock.sleep(50)
    }
}

internal fun View.tree(): Sequence<View> = sequence {
    yield(this@tree)
    if (this@tree is ViewGroup) for (i in 0 until childCount) yieldAll(getChildAt(i).tree())
}

internal fun Instrumentation.longPress(label: TextView, offset: Int) =
    touchText(label, offset, hold = true)

internal fun Instrumentation.touchText(label: TextView, offset: Int, hold: Boolean = false) {
    // Allow the previous floating menu to finish closing and the IME to
    // resize the window before choosing a screen coordinate for the word.
    waitForIdleSync()
    val (x, y) = ui {
        val at = IntArray(2)
        label.getLocationOnScreen(at)
        val layout = label.layout
        val line = layout.getLineForOffset(offset)
        (at[0] + label.totalPaddingLeft + layout.getPrimaryHorizontal(offset)) to
            (at[1] + label.totalPaddingTop + (layout.getLineTop(line) + layout.getLineBottom(line)) / 2f)
    }
    val down = SystemClock.uptimeMillis()
    fun send(action: Int) {
        val event = MotionEvent.obtain(down, SystemClock.uptimeMillis(), action, x, y, 0)
        // Android 15 can select text for a generic pointer without showing
        // the floating menu or drag handles. Inject both events as touch.
        event.source = InputDevice.SOURCE_TOUCHSCREEN
        try { sendPointerSync(event) } finally { event.recycle() }
    }
    send(MotionEvent.ACTION_DOWN)
    try {
        if (hold) await("long press on text") { !label.isAttachedToWindow || label.hasSelection() }
    } finally {
        send(MotionEvent.ACTION_UP)
    }
}

internal fun Activity.observeSelection(changed: (ActionMode?) -> Unit) {
    var selection: ActionMode? = null
    // A selected range alone does not mean Android has started its
    // native handle controller. Watch for a real floating selection menu.
    val callback = checkNotNull(window.callback)
    window.callback = object : Window.Callback by callback {
        override fun onActionModeStarted(mode: ActionMode) {
            callback.onActionModeStarted(mode)
            if (mode.type == ActionMode.TYPE_FLOATING) {
                selection = mode
                changed(mode)
            }
        }
        override fun onActionModeFinished(mode: ActionMode) {
            callback.onActionModeFinished(mode)
            if (selection === mode) {
                selection = null
                changed(null)
            }
        }
    }
}

internal fun Instrumentation.editorInputChecks() = withEditorWindow { host ->
    val initial = "- [x] First\n- [ ] Last"
    var source = initial
    var selection: ActionMode? = null
    val body = ui {
        host.observeSelection { selection = it }
        val page = MarkdownEditor(host, initial) { source = it }
        host.setContentView(ScrollView(host).apply {
            // Leave the status bar clear on edge-to-edge Android versions.
            setPadding(host.dp(16), host.dp(48), host.dp(16), 0)
            addView(page)
        })
        page.restore(false, initial.indexOf('\n'), true)
        page
    }
    val keyboard = host.getSystemService(InputMethodManager::class.java)
    fun field() = body.tree().filterIsInstance<MarkdownInput>().single()
    fun typing() = field().isFocused && keyboard.isActive(field())
    fun handlesVisible(): Boolean {
        if (selection?.menu?.findItem(android.R.id.copy) == null) return false
        // Android draws each native handle in its own sub-panel window.
        if (Build.VERSION.SDK_INT < 29) return true
        return WindowInspector.getGlobalWindowViews().count {
            val params = it.layoutParams as? WindowManager.LayoutParams
            params?.type == WindowManager.LayoutParams.TYPE_APPLICATION_SUB_PANEL &&
                it.isShown && it.width > 0 && it.height > 0
        } >= 2
    }
    // An attached hardware keyboard may suppress the software keyboard.
    fun shown() = Build.VERSION.SDK_INT >= 30 && body.rootWindowInsets.isVisible(WindowInsets.Type.ime())
    await("checklist input connection") { typing() }
    if (Build.VERSION.SDK_INT >= 30 && host.resources.configuration.keyboard == Configuration.KEYBOARD_NOKEYS) {
        await("software keyboard") { shown() }
    }
    val wasVisible = ui { shown() }
    for (marker in listOf("- [ ] ", "- [x] ", "- [x]", "- [ ]")) {
        val row = "- [x] Top\n$marker"
        ui { body.replace("$row\n- [ ] Next", row.length) }
        await("empty checklist input") { typing() && field().isLaidOut }
        ui {
            val input = field()
            check(input.text.isEmpty()) { input.text }
            val keyboardInput = checkNotNull(input.onCreateInputConnection(EditorInfo()))
            keyboardInput.beginBatchEdit()
            check(keyboardInput.commitText("A", 1))
            check(source == "- [x] Top\n${marker.trimEnd()} A\n- [ ] Next") { source }
            check(keyboardInput.deleteSurroundingText(1, 0))
            check(keyboardInput.deleteSurroundingTextInCodePoints(1, 0))
            check(source == "- [x] Top\n- [ ] Next" && body.caret == 9) { source }
            check(keyboardInput.deleteSurroundingText(1, 0))
            keyboardInput.endBatchEdit()
            check(source == "- [x] To\n- [ ] Next" && field() === input && typing()) { source }
        }
    }
    ui { body.replace(initial, initial.indexOf('\n')) }
    await("original checklist input") { typing() && field().isLaidOut }
    ui {
        val input = field()
        val info = EditorInfo()
        val connection = checkNotNull(input.onCreateInputConnection(info))
        check(info.imeOptions and EditorInfo.IME_MASK_ACTION == EditorInfo.IME_ACTION_NONE)
        connection.beginBatchEdit()
        check(connection.commitText("\n", 1))
        check(connection.setComposingText("Mid", 1))
        check(connection.commitText("Middle", 1))
        connection.endBatchEdit()
        check(source == "- [x] First\n- [ ] Middle\n- [ ] Last")
        check(field() === input && typing())
        check(body.tree().filterIsInstance<CheckBox>().map { it.isChecked }.toList() == listOf(true, false, false))
        val now = SystemClock.uptimeMillis()
        for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) {
            val key = KeyEvent(now, now, action, KeyEvent.KEYCODE_ENTER, 0, 0, -1, 0,
                KeyEvent.FLAG_EDITOR_ACTION or KeyEvent.FLAG_SOFT_KEYBOARD)
            check(input.dispatchKeyEvent(key))
        }
        check(connection.commitText("More", 1))
        if (Build.VERSION.SDK_INT >= 33) check(connection.commitText("\n", 1, TextAttribute.Builder().build()))
        else check(connection.commitText("\n", 1))
        input.onEditorAction(EditorInfo.IME_ACTION_NONE)
        check(connection.commitText("Paragraph", 1))
        check(source == "- [x] First\n- [ ] Middle\n- [ ] More\n\nParagraph\n- [ ] Last") { source }
        check(field() === input && typing())
    }
    waitForIdleSync()
    ui {
        check(typing() && (!wasVisible || shown()))
        body.replace("A\n\nB\n\nq**C**", 6)
    }
    await("last paragraph") { typing() && field().isLaidOut }
    ui {
        val input = field()
        val connection = checkNotNull(input.onCreateInputConnection(EditorInfo()))
        fun backspace() {
            check(input.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_DEL)))
            input.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_UP, KeyEvent.KEYCODE_DEL))
        }
        // A selection starting at zero still belongs to this paragraph.
        input.setSelection(0, 1)
        backspace()
        check(source == "A\n\nB\n\n**C**" && body.caret == 6)
        // Cross two paragraph boundaries without tapping or reconnecting.
        connection.beginBatchEdit()
        for (prefix in listOf("A\n\nB\n", "A\n\nB", "A\n\n")) {
            check(connection.deleteSurroundingText(1, 0))
            check(source == "$prefix**C**" && body.caret == prefix.length) { source }
        }
        backspace()
        check(source == "A\n**C**" && body.caret == 2)
        check(connection.deleteSurroundingText(1, 0))
        check(connection.commitText("!", 1))
        connection.endBatchEdit()
        check(source == "A!**C**" && body.caret == 2 && input.text.toString() == "A!C")
        check(field() === input && typing())
    }
    waitForIdleSync()
    ui {
        check(typing() && (!wasVisible || shown()))
        body.replace("A\n\n", 3)
    }
    await("trailing empty line") { typing() && field().isLaidOut }
    ui {
        val input = field()
        val connection = checkNotNull(input.onCreateInputConnection(EditorInfo()))
        for (expected in listOf("A\n", "A", "")) {
            check(connection.deleteSurroundingTextInCodePoints(1, 0))
            check(source == expected && body.caret == expected.length)
            check(field() === input && typing())
        }
        check(connection.commitText("Again", 1) && source == "Again")
    }
    waitForIdleSync()
    ui {
        check(typing() && (!wasVisible || shown()))
        val old = checkNotNull(field().onCreateInputConnection(EditorInfo()))
        val table = "| A | B |\n| --- | --- |\n| 1 | 2 |"
        body.replace(table, 2)
        old.commitText("stale", 1)
        check(body.noteText == table && field().text.toString() == "A")
    }
    await("first table cell") { typing() && field().isLaidOut }
    ui {
        val first = field()
        first.onEditorAction(EditorInfo.IME_ACTION_NEXT)
        check(field() !== first && field().isFocused && field().text.toString() == "B")
    }
    await("next table cell") { typing() && field().isLaidOut }
    ui {
        check(!wasVisible || shown())
        body.replace("A **bold** end\n\n## Other")
    }
    await("rendered text") {
        body.tree().filterIsInstance<TextView>().any { it.isLaidOut && it.text.toString() == "A bold end" }
    }
    val label = ui { body.tree().filterIsInstance<TextView>().single { it.text.toString() == "A bold end" } }
    longPress(label, 4)
    await("formatted selection handles", ::handlesVisible)
    ui {
        val input = field()
        check(input.selectionStart == 2 && input.selectionEnd == 6)
        body.keyboardHidden()
        check(field() === input && input.hasSelection())
        check("<strong>bold</strong>" in input.selectedClip()!!.getItemAt(0).htmlText.orEmpty())
        check(input.text.endsWith("Other"))
        input.setSelection(2, input.text.indexOf('\n'))
        check(input.copySelection(true) { true })
        check(body.noteText == "A \n\n## Other")
        body.switchMode()
    }
    await("source input connection") {
        typing() && selection == null && field().isLaidOut && !field().isLayoutRequested
    }
    longPress(ui { field() }, 8)
    await("Markdown selection handles", ::handlesVisible)
    ui {
        val input = field()
        val clip = input.selectedClip()!!.getItemAt(0)
        check(clip.htmlText == null && clip.text.toString() == "Other")
        val events = mutableListOf<Boolean>()
        body.onHistory = { events.add(it) }
        check(input.onTextContextMenuItem(android.R.id.undo))
        check(input.onTextContextMenuItem(android.R.id.redo))
        check(events == listOf(false, true))
    }
}
