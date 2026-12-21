package app.densenotes

import android.app.Instrumentation
import android.os.SystemClock
import android.view.ActionMode
import android.view.Menu
import android.view.MotionEvent
import android.widget.ScrollView
import android.widget.TextView

internal fun Instrumentation.selectAllChecks() = withEditorWindow { host ->
    val note = "**First**\n\n- [x] Next\n\n## Last"
    var menu: ActionMode? = null
    val page = ui {
        host.observeSelection { menu = it }
        val editor = MarkdownEditor(host, note) {}
        host.setContentView(ScrollView(host).apply {
            setPadding(host.dp(16), host.dp(48), host.dp(16), 0)
            addView(editor)
        })
        editor
    }
    fun field() = page.tree().filterIsInstance<MarkdownInput>().single()
    fun first() = page.tree().filterIsInstance<TextView>().first { it.text.toString() == "First" }
    fun copyReady() = menu?.menu?.findItem(android.R.id.copy)?.isVisible == true

    // Selecting one word already covers the entire active field. Android
    // normally removes Select all here, even with more paragraphs below.
    await("one-word block") { first().isLaidOut }
    longPress(ui { first() }, 2)
    await("visible Select all action") {
        copyReady() && menu?.menu?.findItem(android.R.id.selectAll)?.isVisible == true
    }
    ui {
        val actions = checkNotNull(menu).menu
        check(actions.findItem(android.R.id.selectAll).order < actions.findItem(android.R.id.cut).order)
        check(actions.performIdentifierAction(android.R.id.selectAll, Menu.FLAG_PERFORM_NO_CLOSE))
    }
    await("whole formatted note") { copyReady() && field().selectedNote == note }
    ui {
        val html = field().selectedClip()!!.getItemAt(0).htmlText.orEmpty()
        check("<strong>First</strong>" in html && "checkbox" in html && "<h2>Last</h2>" in html)
        field().setSelection(1, 4)
        check(field().selectedNote == null)
        page.finishBlock()
    }
    await("selection closed") { menu == null && first().isLaidOut }

    // The persistent note action can start a selection without prior focus.
    ui { page.selectAll() }
    await("formatted note actions") { copyReady() && field().selectedNote == note }
    ui {
        check(field().copySelection(false) { true })
        page.switchMode()
    }
    await("Markdown field") { menu == null && field().isLaidOut && field().isFocused }
    ui { page.selectAll() }
    await("Markdown note actions") { copyReady() && field().selectionStart == 0 && field().selectionEnd == note.length }
    ui {
        val item = field().selectedClip()!!.getItemAt(0)
        check(item.htmlText == null && item.text.toString() == note)
        page.restore(false, 0, false)
        page.replace("| A | B |\n| --- | --- |\n| 1 | 2 |", 0)
    }
    await("empty selection anchor before a table") { menu == null && field().length() == 0 && field().isLaidOut }
    ui { page.selectAll() }
    await("table selection actions") { copyReady() && field().selectedNote == page.noteText }
    ui {
        val now = SystemClock.uptimeMillis()
        for (action in listOf(MotionEvent.ACTION_DOWN, MotionEvent.ACTION_CANCEL)) {
            val event = MotionEvent.obtain(now, now, action, 2f, 2f, 0)
            try { field().dispatchTouchEvent(event) } finally { event.recycle() }
        }
        check(field().selectedNote == null && page.noteText.isNotEmpty())
        page.selectAll()
    }
    await("table reselected") { copyReady() && field().selectedNote == page.noteText }
    ui {
        page.keyboardHidden()
        check(field().copySelection(true) { "<table" in it.getItemAt(0).htmlText.orEmpty() })
        check(page.noteText.isEmpty())
        page.selectAll()
        check(field().selectedNote == null)
    }
}
