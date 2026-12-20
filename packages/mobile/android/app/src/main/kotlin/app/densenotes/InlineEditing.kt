package app.densenotes

import android.graphics.Typeface
import android.text.Editable
import android.text.Spanned
import android.text.TextUtils
import android.text.TextWatcher
import android.text.style.CharacterStyle
import mobile.Mobile
import org.json.JSONObject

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
    private var headingHashes = 0
    private var priorHashes = -1
    private val styles = mutableListOf<CharacterStyle>()
    var lastCaret = 0
        private set

    init {
        render(cursor, select = true)
        field.addTextChangedListener(this)
    }

    fun sourceOffset(offset: Int) = if (projected) Mobile.inlineOffset(source, (offset + prefix).toLong(), true).toInt()
        else offset.coerceIn(0, source.length)

    fun visibleOffset(offset: Int) = if (projected)
        (Mobile.inlineOffset(source, offset.toLong(), false).toInt() - prefix).coerceAtLeast(0)
        else offset.coerceIn(0, source.length)

    fun selection(from: Int, to: Int): String {
        if (from == 0 && to == field.length()) return source
        return Mobile.inlineSelection(source, (from + prefix).toLong(), (to + prefix).toLong())
    }

    fun resetHeadingSequence() { headingHashes = 0 }

    override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {
        if (rendering) return
        // Capture the previous run before Android moves the selection for
        // this insertion. A replacement or paste always edits the title.
        priorHashes = if (level > 0 && start == 0 && count == 0 && after > 0 && !field.pasting)
            headingHashes else -1
        resetHeadingSequence()
    }

    override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {
        if (rendering) return
        editEnd = start + count
        typedStar = count == 1 && s?.get(start) == '*' && !field.pasting
    }

    override fun afterTextChanged(s: Editable) {
        if (rendering) return
        if (priorHashes >= 0 && retypeHeading(s)) return
        if (projected || typedStar) {
            val value = source.take(prefix) + s
            val caret = (editEnd + prefix).toLong()
            val edit = JSONObject(if (typedStar) Mobile.inlineStar(source, value, caret)
                else Mobile.inlineEdit(source, value, caret))
            source = edit.getString("Text")
            editEnd = edit.getInt("Start")
        } else source = s.toString()
        render(editEnd, select = false)
        changed(source)
    }

    // An IME may commit several hashes and the separator in one edit.
    private fun retypeHeading(text: Editable): Boolean {
        val space = text[editEnd - 1] == ' '
        val count = if (space) editEnd - 1 else editEnd
        if (count == 0 && priorHashes == 0 || (0 until count).any { text[it] != '#' }) return false
        val next = (priorHashes + count).coerceAtMost(6)
        val edit = JSONObject(Mobile.retypeHeading(source, next.toLong()))
        if (edit.getInt("Start") == 0) return false
        val old = source
        source = edit.getString("Text")
        render(edit.getInt("Start"), select = true)
        headingHashes = if (space) 0 else next
        if (old != source) changed(source)
        return true
    }

    fun clearHeading(): Boolean {
        resetHeadingSequence()
        if (prefix == 0 || field.selectionStart != 0 || field.selectionEnd != 0) return false
        source = source.drop(prefix)
        render(0, select = true)
        changed(source)
        return true
    }

    fun insertBreak() {
        resetHeadingSequence()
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
