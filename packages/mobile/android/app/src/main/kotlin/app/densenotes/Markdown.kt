package app.densenotes

import android.annotation.SuppressLint
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.text.InputFilter
import android.text.SpannableString
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.CharacterStyle
import android.text.style.ParagraphStyle
import android.text.style.StrikethroughSpan
import android.text.style.StyleSpan
import android.text.style.TypefaceSpan
import android.text.style.URLSpan
import android.view.DragEvent
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.MotionEvent
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputConnectionWrapper
import android.widget.CheckBox
import android.widget.EditText
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.TableLayout
import android.widget.TableRow
import android.widget.TextView
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

// Convert semantic HTML via the same parser as desktop. Drop style spans from IMEs and drag/drop.
internal class MarkdownInput(context: Context) : EditText(context) {
    var enter: (() -> Boolean)? = null
    private var rich: InlineEditing? = null
    var pasting = false
        private set

    fun bind(value: String, cursor: Int, formatted: Boolean, headings: Boolean = false, changed: (String) -> Unit) {
        if (formatted) {
            rich = InlineEditing(this, value, cursor.coerceIn(0, value.length), headings, changed)
        } else {
            setText(value)
            setSelection(cursor.coerceIn(0, value.length))
            watch { changed(text.toString()) }
        }
    }

    fun sourceOffset(offset: Int) = rich?.sourceOffset(offset.coerceAtLeast(0)) ?: offset.coerceAtLeast(0)
    fun visibleOffset(offset: Int) = rich?.visibleOffset(offset.coerceAtLeast(0)) ?: offset.coerceIn(0, length())
    fun insertBreak() = rich?.insertBreak() != null

    override fun onSelectionChanged(selStart: Int, selEnd: Int) {
        super.onSelectionChanged(selStart, selEnd)
        if (selStart != 0 || selEnd != 0) rich?.resetHeadingSequence()
    }

    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean {
        if (keyCode == KeyEvent.KEYCODE_DEL && event.hasNoModifiers() && rich?.clearHeading() == true) return true
        if ((keyCode == KeyEvent.KEYCODE_ENTER || keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER) &&
            event.hasNoModifiers() && enter?.invoke() == true) return true
        return super.onKeyDown(keyCode, event)
    }

    // Some software keyboards commit a newline instead of sending Enter.
    // Keep paste, composing text and multi-line commits on the native path.
    override fun onCreateInputConnection(outAttrs: EditorInfo): InputConnection? {
        val connection = super.onCreateInputConnection(outAttrs) ?: return null
        return object : InputConnectionWrapper(connection, false) {
            override fun deleteSurroundingText(beforeLength: Int, afterLength: Int): Boolean {
                if (beforeLength == 1 && afterLength == 0 && rich?.clearHeading() == true) return true
                return super.deleteSurroundingText(beforeLength, afterLength)
            }

            override fun deleteSurroundingTextInCodePoints(beforeLength: Int, afterLength: Int): Boolean {
                if (beforeLength == 1 && afterLength == 0 && rich?.clearHeading() == true) return true
                return super.deleteSurroundingTextInCodePoints(beforeLength, afterLength)
            }

            override fun commitText(text: CharSequence?, newCursorPosition: Int): Boolean {
                if (text?.toString() == "\n") {
                    finishComposingText()
                    if (enter?.invoke() == true) return true
                }
                return super.commitText(text, newCursorPosition)
            }
        }
    }

    init {
        showCaret()
        setOnFocusChangeListener { _, _ -> rich?.resetHeadingSequence() }
        filters = arrayOf(InputFilter { text, start, end, _, _, _ ->
            if (text !is Spanned) return@InputFilter null
            // Dropping the IME's composing spans can duplicate words while typing.
            val styles = text.getSpans(start, end, Any::class.java).filter {
                (it is CharacterStyle || it is ParagraphStyle) &&
                    (text.getSpanFlags(it) and Spanned.SPAN_COMPOSING) == 0
            }
            if (styles.isEmpty()) null else SpannableString(text.subSequence(start, end)).apply {
                styles.forEach { removeSpan(it) }
            }
        })
    }

    override fun onTextContextMenuItem(id: Int): Boolean {
        if (id != android.R.id.paste && id != android.R.id.pasteAsPlainText)
            return super.onTextContextMenuItem(id)
        val clip = context.getSystemService(ClipboardManager::class.java).primaryClip ?: return false
        val content = (0 until clip.itemCount).joinToString("\n") { index ->
            val item = clip.getItemAt(index)
            val html = if (id == android.R.id.paste) item.htmlText.orEmpty() else ""
            Mobile.paste(item.text?.toString().orEmpty(), html)
        }
        insertMarkdown(content)
        return true
    }

    // A pasted or dropped delimiter is Markdown, even if it's just one star.
    private inline fun <T> asPaste(insert: () -> T): T {
        val previous = pasting
        pasting = true
        return try { insert() } finally { pasting = previous }
    }

    override fun onDragEvent(event: DragEvent) = asPaste { super.onDragEvent(event) }

    fun insertMarkdown(markdown: String) {
        val content = markdown.replace("\r\n", "\n")
        if (content.isEmpty()) return
        val a = selectionStart.coerceAtLeast(0)
        val b = selectionEnd.coerceAtLeast(0)
        asPaste { text.replace(minOf(a, b), maxOf(a, b), content) }
        setSelection((rich?.lastCaret ?: (minOf(a, b) + content.length)).coerceIn(0, length()))
    }
}

internal fun JSONObject.styles(span: (CharacterStyle) -> Unit) {
    if (optBoolean("Bold")) span(StyleSpan(Typeface.BOLD))
    if (optBoolean("Italic")) span(StyleSpan(Typeface.ITALIC))
    if (optBoolean("Strike")) span(StrikethroughSpan())
    if (optBoolean("Code")) span(TypefaceSpan("monospace"))
}

// Task completion affects the whole label independently of explicit ~~spans~~.
internal fun TextView.showTaskCompletion(checked: Boolean) {
    paintFlags = if (checked) paintFlags or Paint.STRIKE_THRU_TEXT_FLAG
        else paintFlags and Paint.STRIKE_THRU_TEXT_FLAG.inv()
}

// One native view per run of blank lines, with a distinct tap position per line.
@SuppressLint("ClickableViewAccessibility")
internal fun Context.blankLines(count: Int, edit: (Int) -> Unit) = label("\n".repeat(count - 1), 17).apply {
    setLineSpacing(0f, 1.15f)
    contentDescription = "Edit blank line"
    var line = 0
    setOnTouchListener { _, event ->
        if (event.actionMasked == MotionEvent.ACTION_UP)
            line = layout.getLineForVertical(event.y.toInt()).coerceIn(0, count - 1)
        false
    }
    setOnClickListener { edit(line); line = 0 }
}

// Observe the release position but let the platform perform the click normally.
// Keyboard and TalkBack activation edit the block at the start of its text.
@SuppressLint("ClickableViewAccessibility")
private fun Context.richText(
    runs: JSONArray?, edit: (Int) -> Unit, size: Int = 17, bold: Boolean = false
): TextView {
    val value = SpannableStringBuilder()
    val starts = mutableListOf<Pair<Int, Int>>()
    for (i in 0 until (runs?.length() ?: 0)) {
        val run = runs!!.getJSONObject(i)
        val start = value.length
        starts.add(start to run.getInt("Start"))
        value.append(run.getString("Text"))
        fun span(style: CharacterStyle) = value.setSpan(style, start, value.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        run.styles(::span)
        run.optString("URL").takeIf { it.isNotEmpty() }?.let { span(URLSpan(it)) }
    }
    return label(value, size, bold = bold).apply {
        setLineSpacing(0f, 1.15f)
        var release = -1
        setOnTouchListener { _, event ->
            if (event.actionMasked == MotionEvent.ACTION_UP) release = getOffsetForPosition(event.x, event.y)
            false
        }
        setOnClickListener {
            val offset = release.coerceIn(0, value.length)
            val link = if (release >= 0) value.getSpans(offset, offset, URLSpan::class.java).firstOrNull() else null
            release = -1
            if (link != null) {
                link.onClick(this)
            } else {
                val run = starts.lastOrNull { it.first <= offset }
                edit(if (run == null) 0 else run.second + offset - run.first)
            }
        }
        // A paragraph consisting entirely of a link must still be editable.
        if (value.getSpans(0, value.length, URLSpan::class.java).isNotEmpty()) {
            setOnLongClickListener { edit(starts.first().second); true }
        }
    }
}

internal fun Context.table(
    block: JSONObject, selected: Cell?, field: MarkdownInput?, edit: (Int, Int, Int) -> Unit
): View {
    val rows = block.getJSONArray("Rows")
    val align = block.optJSONArray("Align")
    val grid = TableLayout(this).apply { setBackgroundColor(edge) }
    for (i in 0 until rows.length()) {
        val row = rows.getJSONArray(i)
        val line = TableRow(this)
        for (j in 0 until row.length()) {
            val current = selected?.row == i && selected.col == j
            val cell = if (current) requireNotNull(field) else
                richText(row.optJSONArray(j), { offset -> edit(i, j, offset) }, 15, i == 0)
            cell.apply {
                if (current) background = rounded(Color.WHITE, 0).apply { setStroke(dp(2), blue) }
                else setBackgroundColor(if (i == 0) surface else Color.WHITE)
                pad(10, 8)
                minHeight = dp(48)
                minWidth = dp(104)
                maxWidth = dp(280)
                gravity = Gravity.CENTER_VERTICAL or when (align?.optString(j)?.lowercase()) {
                    "center" -> Gravity.CENTER_HORIZONTAL
                    "right" -> Gravity.END
                    else -> Gravity.START
                }
            }
            line.addView(cell, TableRow.LayoutParams(-2, -1).apply {
                setMargins(1, 1, if (j == row.length() - 1) 1 else 0, if (i == rows.length() - 1) 1 else 0)
            })
        }
        grid.addView(line)
    }
    return HorizontalScrollView(this).apply {
        addView(grid)
        layoutParams = LinearLayout.LayoutParams(-1, -2).apply { bottomMargin = dp(14) }
    }
}

internal fun Context.formattedBlock(block: JSONObject, edit: (Int) -> Unit, toggle: (Int) -> Unit): View {
    val kind = block.getString("Kind")
    val line = row()
    val depth = block.optInt("Depth").coerceIn(0, 8)
    line.setPadding(dp(depth * 16), 0, 0, 0)
    val runs = block.optJSONArray("Runs")
    line.setOnClickListener { edit(block.getInt("Start")) }
    when (kind) {
        "rule" -> {
            line.minimumHeight = dp(32)
            line.addView(View(this).apply { setBackgroundColor(edge) }, -1, 1)
        }
        "heading" -> line.fill(richText(runs, edit, (29 - 3 * block.getInt("Level")).coerceAtLeast(17), true))
        "task" -> {
            val text = richText(runs, edit)
            val check = CheckBox(this).apply {
                contentDescription = text.text
                isChecked = block.optBoolean("Checked")
                text.showTaskCompletion(isChecked)
                setOnClickListener { toggle(block.getInt("Offset")) }
            }
            line.addView(check)
            line.fill(text)
        }
        "item" -> {
            line.addView(label(block.optString("Marker") + "  ", 17))
            line.fill(richText(runs, edit))
        }
        "quote" -> {
            line.addView(View(this).apply { setBackgroundColor(edge) }, dp(3), -1)
            line.fill(richText(runs, edit).apply { setTextColor(neutral); pad(12, 4) })
        }
        "code" -> line.fill(richText(runs, edit, 15).apply { background = rounded(surface); pad(12, 12) })
        else -> line.fill(richText(runs, edit))
    }
    line.layoutParams = LinearLayout.LayoutParams(-1, -2).apply {
        bottomMargin = dp(if (kind == "task" || kind == "item") 4 else 14)
    }
    return line
}
