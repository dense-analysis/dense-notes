package app.densenotes

import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Typeface
import android.text.Editable
import android.text.Spanned
import android.text.TextUtils
import android.text.TextWatcher
import android.text.style.CharacterStyle
import android.text.style.RelativeSizeSpan
import android.text.style.ReplacementSpan
import android.text.style.StrikethroughSpan
import android.text.style.StyleSpan
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.ceil

// Keep markers atomic for Android's drag handles. Their original characters
// are still present for source offsets, copy, cut and replacement.
internal class BlockMarker(
    val kind: String, private val label: String, private val indent: Int
) : ReplacementSpan() {
    override fun getSize(paint: Paint, text: CharSequence, start: Int, end: Int, fm: Paint.FontMetricsInt?) =
        indent + ceil(paint.measureText(label)).toInt()

    override fun draw(canvas: Canvas, text: CharSequence, start: Int, end: Int, x: Float, top: Int, y: Int,
                      bottom: Int, paint: Paint) = canvas.drawText(label, x + indent, y.toFloat(), paint)
}

// Edit the visible text in place. Go owns the Markdown, including delimiters
// hidden between runs. Keep the same Editable and the IME's composing spans.
internal class InlineEditing(
    private val field: MarkdownInput, initial: String, cursor: Int,
    private val headings: Boolean, private val changed: (String) -> Unit
) : TextWatcher {
    private var source = initial
    private var prefix = 0
    private var level = 0
    private var rendering = false
    private var projected = false
    private var editEnd = 0
    private var typedStar = false
    private var typedSpace = false
    private val styles = mutableListOf<CharacterStyle>()
    var lastCaret = 0
        private set

    init {
        render(cursor, select = true)
        field.addTextChangedListener(this)
    }

    fun detach() {
        field.removeTextChangedListener(this)
        styles.forEach(field.text::removeSpan)
    }

    // During a cross-block selection the native field replaces the rows.
    // Parse the visible text so offsets already exclude inline delimiters.
    fun styleBlocks() {
        val text = field.text
        val blocks = JSONArray(Mobile.parse(text.toString()))
        for (i in 0 until blocks.length()) {
            val block = blocks.getJSONObject(i)
            val start = block.getInt("Start")
            val label = start + block.getInt("Prefix")
            val end = block.getInt("End")
            fun span(style: CharacterStyle, from: Int = label, to: Int = end) {
                if (from >= to) return
                styles.add(style)
                text.setSpan(style, from, to, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            }
            val kind = block.getString("Kind")
            val marker = when (kind) {
                "task" -> if (block.getBoolean("Checked")) {
                    span(StrikethroughSpan())
                    "☑  "
                } else "☐  "
                "item" -> block.getString("Marker") + "  "
                "heading" -> {
                    span(StyleSpan(Typeface.BOLD))
                    span(RelativeSizeSpan((29 - 3 * block.getInt("Level")).coerceAtLeast(17) / 17f))
                    ""
                }
                else -> continue
            }
            val indent = field.context.dp(block.getInt("Depth").coerceIn(0, 8) * 16)
            span(BlockMarker(kind, marker, indent), start, label)
        }
    }

    fun sourceOffset(offset: Int) = if (projected) Mobile.inlineOffset(source, (offset + prefix).toLong(), true).toInt()
        else offset.coerceIn(0, source.length)

    fun visibleOffset(offset: Int) = if (projected)
        (Mobile.inlineOffset(source, offset.toLong(), false).toInt() - prefix).coerceAtLeast(0)
        else offset.coerceIn(0, source.length)

    fun selection(from: Int, to: Int): String {
        if (from == 0 && to == field.length()) return source
        // Copying a complete label should still include its checkbox,
        // bullet or heading after the field expands to the whole note.
        val text = field.text
        val marker = text.getSpans(from, from, BlockMarker::class.java).firstOrNull()
        val start = if (marker != null && text.getSpanEnd(marker) == from &&
            (to == text.length || text[to] == '\n')) text.getSpanStart(marker) else from
        return Mobile.inlineSelection(source, (start + prefix).toLong(), (to + prefix).toLong())
    }

    override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}

    override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {
        if (rendering) return
        editEnd = start + count
        // IMEs may commit the hashes and space together. Space alone
        // replacing a selection is an ordinary edit.
        typedSpace = level > 0 && !field.pasting && count > 0 && (before == 0 || count > 1) &&
            editEnd in 2..7 && s?.get(editEnd - 1) == ' '
        typedStar = count == 1 && s?.get(start) == '*' && !field.pasting
    }

    override fun afterTextChanged(s: Editable) {
        if (rendering) return
        if (projected || typedStar) {
            val value = source.take(prefix) + s
            val caret = (editEnd + prefix).toLong()
            val edit = JSONObject(if (typedStar) Mobile.inlineStar(source, value, caret)
                else Mobile.inlineEdit(source, value, caret))
            source = edit.getString("Text")
            editEnd = edit.getInt("Start")
            if (typedSpace) {
                val heading = JSONObject(Mobile.retypeHeading(source, editEnd.toLong()))
                if (heading.getInt("Start") > 0) {
                    source = heading.getString("Text")
                    editEnd = heading.getInt("Start")
                }
            }
        } else source = s.toString()
        render(editEnd, select = false)
        changed(source)
    }

    fun clearHeading(): Boolean {
        if (prefix == 0 || field.selectionStart != 0 || field.selectionEnd != 0) return false
        source = source.drop(prefix)
        render(0, select = true)
        changed(source)
        return true
    }

    fun insertBreak() {
        val start = sourceOffset(field.selectionStart.coerceAtLeast(0))
        val end = sourceOffset(field.selectionEnd.coerceAtLeast(0))
        val edit = JSONObject(Mobile.inlineBreak(source, start.toLong(), end.toLong()))
        source = edit.getString("Text")
        render(edit.getInt("Start"), select = true)
        changed(source)
    }

    private fun render(caret: Int, select: Boolean) {
        val data = if (source.any { it == '*' || it == '_' || it == '~' || it == '`' || it == '#' })
            JSONObject(Mobile.inline(source)) else null
        val heading = if (headings) data?.optInt("Level") ?: 0 else 0
        prefix = if (heading > 0) data!!.getInt("Prefix") else 0
        if (heading != level) {
            level = heading
            field.typeface = if (heading > 0) Typeface.DEFAULT_BOLD else Typeface.DEFAULT
            field.textSize = if (heading > 0) (29 - 3 * heading).coerceAtLeast(17).toFloat() else 17f
            field.hint = if (heading > 0) "Heading" else "Write a note…"
        }
        val visible = (data?.getString("Text") ?: source).drop(prefix)
        projected = visible != source
        val text = field.text
        rendering = true
        try {
            // Remove only our own presentation spans. Native spelling,
            // selection and composing markers must survive ordinary typing.
            styles.forEach(text::removeSpan)
            styles.clear()
            val replace = !TextUtils.equals(text, visible)
            if (replace) {
                val old = text.toString()
                val left = old.commonPrefixWith(visible).length
                val right = minOf(old.commonSuffixWith(visible).length, minOf(old.length, visible.length) - left)
                text.replace(left, old.length - right, visible, left, visible.length - right)
            }
            val runs = data?.optJSONArray("Runs")
            for (i in 0 until (runs?.length() ?: 0)) {
                val run = runs!!.getJSONObject(i)
                val from = run.getInt("Start") - prefix
                val to = from + run.getString("Text").length
                if (to <= 0) continue
                run.styles { span ->
                    styles.add(span)
                    text.setSpan(span, from.coerceAtLeast(0), to, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
                }
            }
            lastCaret = visibleOffset(caret)
            if (select || replace) field.setSelection(lastCaret)
        } finally {
            rendering = false
        }
    }
}
