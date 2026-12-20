package app.densenotes

import android.content.Context
import android.graphics.Typeface
import android.os.Build
import android.text.InputType
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.inputmethod.InputMethodManager
import android.widget.LinearLayout
import mobile.Mobile
import org.json.JSONArray

// Keep a single Markdown document. Only the touched block becomes an EditText.
// No serialization of rendered views, so untouched source survives exactly.
internal class MarkdownEditor(
    context: Context, initial: String, private val changed: (String) -> Unit
) : LinearLayout(context) {
    private var source = initial
    private var active: MarkdownInput? = null
    private var remembered = 0
    private var activeStart = 0
    private var activeEnd = 0
    private val keyboard = context.getSystemService(InputMethodManager::class.java)

    var markdown = false
        private set
    val caret: Int
        get() = (active?.let { activeStart + it.selectionEnd.coerceAtLeast(0) } ?: remembered)
            .coerceIn(0, source.length)

    init {
        orientation = VERTICAL
        pad(0, 12)
        display()
    }

    fun replace(value: String) {
        source = value
        display()
    }

    fun restore(raw: Boolean, cursor: Int, focus: Boolean) {
        markdown = raw
        remembered = cursor.coerceIn(0, source.length)
        display(if (focus) remembered else null)
    }

    fun switchMode() {
        remembered = caret
        markdown = !markdown
        if (!markdown) keyboard.hideSoftInputFromWindow(windowToken, 0)
        display(if (markdown) remembered else null)
    }

    fun finishBlock() {
        if (markdown || active == null || source.isBlank()) return
        remembered = caret
        display()
    }

    // Android 9 and 10 do not expose keyboard visibility via WindowInsets.
    override fun dispatchKeyEventPreIme(event: KeyEvent): Boolean {
        if (Build.VERSION.SDK_INT < 30 && event.keyCode == KeyEvent.KEYCODE_BACK &&
            event.action == KeyEvent.ACTION_UP && !event.isCanceled) post { finishBlock() }
        return super.dispatchKeyEventPreIme(event)
    }

    private fun update(value: String) {
        source = value
        changed(value)
    }

    private fun display(cursor: Int? = null, append: Boolean = false) {
        active = null
        removeAllViews()
        if (markdown || source.isBlank()) {
            input(0, source.length, cursor, full = true)
            return
        }
        val blocks = JSONArray(Mobile.parse(source))
        if (blocks.length() == 0) {
            input(0, source.length, cursor, full = true)
            return
        }

        // Siblings keep their original parsed offsets while the user types.
        // Adjust only offsets following the live edit before resolving a tap.
        val parsedLength = source.length
        fun current(offset: Int) = if (active != null && offset >= activeEnd)
            offset + source.length - parsedLength else offset
        val focus = cursor?.let {
            val indices = 0 until blocks.length()
            indices.firstOrNull { i ->
                val block = blocks.getJSONObject(i)
                cursor in block.getInt("Start")..block.getInt("End")
            } ?: indices.firstOrNull { i -> cursor < blocks.getJSONObject(i).getInt("Start") } ?: indices.last
        }
        for (index in 0 until blocks.length()) {
            val block = blocks.getJSONObject(index)
            val start = block.getInt("Start")
            val end = block.getInt("End")
            if (cursor != null && index == focus) {
                input(start, end, cursor.coerceIn(start, end))
                continue
            }
            addView(context.formattedBlock(block, edit = { offset ->
                display(current(offset.coerceIn(start, end)))
            }, toggle = { offset ->
                remembered = caret
                update(Mobile.toggle(source, current(offset).toLong()))
                keyboard.hideSoftInputFromWindow(windowToken, 0)
                display()
            }))
        }
        if (append) {
            // Delay the separator until text is actually entered.
            val separator = when {
                source.endsWith("\n\n") -> ""
                source.endsWith("\n") -> "\n"
                else -> "\n\n"
            }
            input(source.length, source.length, source.length, full = true, separator = separator)
        } else {
            addView(View(context).apply {
                minimumHeight = context.dp(96)
                contentDescription = "Add a paragraph"
                setOnClickListener { display(append = true) }
            }, LayoutParams(-1, -2, 1f))
        }
    }

    private fun input(start: Int, end: Int, cursor: Int?, full: Boolean = false, separator: String = "") {
        val before = source.substring(0, start)
        val after = source.substring(end)
        activeStart = start + separator.length
        activeEnd = end
        val field = MarkdownInput(context).apply {
            background = null
            pad(0, 0)
            setTextColor(ink)
            setHintTextColor(neutral)
            gravity = Gravity.TOP or Gravity.START
            hint = if (markdown) "Write in Markdown…" else "Write a note…"
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE or
                InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
            if (markdown) typeface = Typeface.MONOSPACE
            setLineSpacing(0f, 1.15f)
            textSize = if (markdown) 16f else 17f
            minLines = if (full) 5 else 1
            setText(source.substring(start, end))
            setSelection(((cursor ?: remembered) - start).coerceIn(0, length()))
            watch {
                if (active === this) update(before + (if (text.isEmpty()) "" else separator) + text + after)
            }
        }
        active = field
        addView(field, LayoutParams(-1, -2, if (full) 1f else 0f).apply {
            bottomMargin = context.dp(14)
        })
        if (cursor != null) field.post {
            if (active === field && field.isAttachedToWindow) {
                field.requestFocus()
                field.bringPointIntoView(field.selectionEnd)
                keyboard.showSoftInput(field, InputMethodManager.SHOW_IMPLICIT)
            }
        }
    }
}
