package app.densenotes

import android.app.Instrumentation
import android.graphics.Rect
import android.os.SystemClock
import android.view.inputmethod.InputMethodManager
import android.widget.TextView

internal fun Instrumentation.editorScrollChecks() = withEditorWindow { host ->
    val paragraph = (1..20).joinToString("\n") { "Line number $it" }
    val note = "## Heading\n\nFirst paragraph\n\n".repeat(8) +
        "$paragraph\n\nLast paragraph\n\n- [ ] Apples\n- [ ] Pears"
    val page = ui { MarkdownEditor(host, note) { error("Tap edited the note") } }
    val scroll = ui {
        val viewport = editorScroll(page)
        viewport.addView(host.column().apply {
            pad(18, 8)
            addView(page)
        })
        // Leave room for the system bars and software keyboard.
        host.setContentView(host.column().apply {
            setPadding(0, host.dp(48), 0, 0)
            addView(viewport, -1, host.dp(220))
        })
        page.restore(false, note.length, true)
        viewport
    }
    val keyboard = host.getSystemService(InputMethodManager::class.java)
    fun field() = page.findFocus() as? MarkdownInput
    fun ready() = field()?.let { it.isLaidOut && !it.isLayoutRequested && keyboard.isActive(it) } == true
    fun line(label: TextView, offset: Int) = Rect().also {
        label.getLineBounds(label.layout.getLineForOffset(offset), it)
        scroll.offsetDescendantRectToMyCoords(label, it)
    }
    fun visible(rect: Rect) = rect.top >= scroll.scrollY && rect.bottom <= scroll.scrollY + scroll.height
    fun label(text: String) = page.tree().filterIsInstance<TextView>().single { it.text.toString() == text }

    // Observe the entire animation. A second request can undo a jump before
    // the final position is checked.
    fun settle() {
        waitForIdleSync()
        SystemClock.sleep(400)
    }
    settle()
    await("last task") { ready() && visible(line(field()!!, 0)) }
    val moves = mutableListOf<Int>()
    ui { scroll.setOnScrollChangeListener { _, _, y, _, _ -> moves.add(y) } }
    fun tap(text: String, offset: Int) {
        val target = ui {
            moves.clear()
            label(text).also { check(visible(line(it, offset))) }
        }
        val before = ui { scroll.scrollY }
        val expected = note.indexOf(text) + offset
        touchText(target, offset)
        await("caret at $expected") { ready() && page.caret == expected }
        settle()
        ui {
            check(page.caret == expected && !field()!!.hasSelection())
            check(moves.isEmpty()) { "Tap at $expected scrolled from $before to $moves" }
            check(visible(line(field()!!, offset)))
        }
    }

    // A keyboard can ask for the new caret before its row has a position.
    var earlyRequest = false
    ui {
        page.viewTreeObserver.addOnGlobalFocusChangeListener { _, next ->
            if (!earlyRequest && next is MarkdownInput && !next.isLaidOut) {
                earlyRequest = true
                next.requestRectangleOnScreen(Rect(0, 0, 1, next.lineHeight))
            }
        }
    }
    tap("Apples", 2)
    ui {
        check(earlyRequest)
        val bottom = line(label("Pears"), 0).bottom
        scroll.scrollTo(0, bottom + host.dp(8) - scroll.height)
    }
    tap("Pears", 3)
    tap("Last paragraph", 5)

    // The tapped line fits, even though most of the paragraph is above it.
    val offset = paragraph.indexOf("number 19")
    ui { scroll.scrollTo(0, line(label(paragraph), offset).centerY() - scroll.height / 2) }
    tap(paragraph, offset)
    tap(paragraph, paragraph.indexOf("number 17"))
    ui { field()!!.setSelection(0) }
    await("off-screen caret in the first line") { ready() && visible(line(field()!!, 0)) }
}
