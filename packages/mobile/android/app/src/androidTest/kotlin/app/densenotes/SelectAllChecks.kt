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

    // Selecting one word already covers the entire first paragraph.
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
        check(field().selectionStart == 0 && field().selectionEnd == field().length())
        check(field().text.endsWith("Last"))
        field().setSelection(1, 4)
        check(field().selectedNote == null)
        page.finishBlock()
    }
    await("selection closed") { menu == null && first().isLaidOut }

    // Open selection handles in an already focused checklist label. Both
    // endpoints must be free to move into other rows and surrounding prose.
    val mixed = "Before\n\n- [x] **Tea** and milk\n- [ ] Bread\n\nAfter"
    ui { page.replace(mixed, mixed.indexOf("Tea")) }
    await("focused task") { field().text.toString() == "Tea and milk" && field().isLaidOut && field().isFocused }
    longPress(ui { field() }, 2)
    await("list selection in the whole note") { field().text.startsWith("Before") && field().text.endsWith("After") }
    await("range in the list label") { field().hasSelection() }
    await("copy action in the list", ::copyReady)
    ui {
        val input = field()
        val visible = input.text
        check(visible.substring(input.selectionStart, input.selectionEnd) == "Tea")
        check(visible.getSpans(0, visible.length, BlockMarker::class.java).size == 2)
        input.setSelection(visible.indexOf("Bread") + 5, 2)
        val html = input.selectedClip()!!.getItemAt(0).htmlText.orEmpty()
        check("fore" in html && "checkbox" in html && "<strong>Tea</strong>" in html && "Bread" in html)
        check(input.onTextContextMenuItem(android.R.id.selectAll))
        check(input.selectedNote == mixed)
        input.setSelection(visible.indexOf("and"), visible.indexOf("After") + 2)
        check(input.selectedNote == null && input.copySelection(true) { true })
        check(page.noteText == "Before\n\n- [x] **Tea** ter") { page.noteText }
    }
    await("task after cross-block cut") { field().text.toString() == "Tea ter" && !field().hasSelection() }
    ui { page.replace(note) }
    await("restored note") { menu == null && first().isLaidOut }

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
