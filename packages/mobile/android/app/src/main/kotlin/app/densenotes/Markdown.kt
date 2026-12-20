package app.densenotes

import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.text.InputFilter
import android.text.SpannableString
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.method.LinkMovementMethod
import android.text.style.CharacterStyle
import android.text.style.ParagraphStyle
import android.text.style.StrikethroughSpan
import android.text.style.StyleSpan
import android.text.style.TypefaceSpan
import android.text.style.URLSpan
import android.view.Gravity
import android.view.View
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
    init {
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
        if (content.isNotEmpty()) {
            val a = selectionStart.coerceAtLeast(0)
            val b = selectionEnd.coerceAtLeast(0)
            text.replace(minOf(a, b), maxOf(a, b), content)
            setSelection(minOf(a, b) + content.length)
        }
        return true
    }
}

private fun Context.richText(runs: JSONArray?, size: Int = 17, bold: Boolean = false): TextView {
    val text = SpannableStringBuilder()
    var links = false
    for (i in 0 until (runs?.length() ?: 0)) {
        val run = runs!!.getJSONObject(i)
        val start = text.length
        text.append(run.getString("Text"))
        fun span(style: CharacterStyle) = text.setSpan(style, start, text.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        if (run.optBoolean("Bold")) span(StyleSpan(Typeface.BOLD))
        if (run.optBoolean("Italic")) span(StyleSpan(Typeface.ITALIC))
        if (run.optBoolean("Strike")) span(StrikethroughSpan())
        if (run.optBoolean("Code")) span(TypefaceSpan("monospace"))
        run.optString("URL").takeIf { it.isNotEmpty() }?.let { span(URLSpan(it)); links = true }
    }
    return label(text, size, bold = bold).apply {
        setTextIsSelectable(true)
        setLineSpacing(0f, 1.15f)
        if (links) movementMethod = LinkMovementMethod.getInstance()
    }
}

private fun Context.table(block: JSONObject): View {
    val rows = block.getJSONArray("Rows")
    val align = block.optJSONArray("Align")
    val grid = TableLayout(this).apply { setBackgroundColor(edge) }
    for (i in 0 until rows.length()) {
        val row = rows.getJSONArray(i)
        val line = TableRow(this)
        for (j in 0 until row.length()) {
            val cell = richText(row.optJSONArray(j), 15, i == 0).apply {
                setBackgroundColor(if (i == 0) surface else Color.WHITE)
                pad(10, 8)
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
    return HorizontalScrollView(this).apply { addView(grid) }
}

// Go supplies safe links, inline styles, and exact task offsets into the Markdown source.
internal fun LinearLayout.render(source: String, toggle: (Long) -> Boolean) {
    val blocks = JSONArray(Mobile.parse(source))
    for (i in 0 until blocks.length()) {
        val block = blocks.getJSONObject(i)
        val kind = block.getString("Kind")
        val line = context.row()
        val depth = block.optInt("Depth").coerceIn(0, 8)
        line.setPadding(context.dp(depth * 16), 0, 0, 0)
        val runs = block.optJSONArray("Runs")
        when (kind) {
            "rule" -> line.addView(View(context).apply { setBackgroundColor(edge) }, -1, 1)
            "table" -> line.fill(context.table(block))
            "heading" -> line.fill(context.richText(runs, (29 - 3 * block.getInt("Level")).coerceAtLeast(17), true))
            "task" -> {
                val text = context.richText(runs)
                val check = CheckBox(context).apply {
                    contentDescription = text.text
                    isChecked = block.optBoolean("Checked")
                    setOnClickListener { if (!toggle(block.getLong("Offset"))) isChecked = !isChecked }
                }
                line.addView(check)
                line.fill(text)
            }
            "item" -> {
                line.addView(context.label(block.optString("Marker") + "  ", 17))
                line.fill(context.richText(runs))
            }
            "quote" -> {
                line.addView(View(context).apply { setBackgroundColor(edge) }, context.dp(3), -1)
                line.fill(context.richText(runs).apply { setTextColor(neutral); pad(12, 4) })
            }
            "code" -> line.fill(context.richText(runs, 15).apply { background = context.rounded(surface); pad(12, 12) })
            else -> line.fill(context.richText(runs))
        }
        addView(line, LinearLayout.LayoutParams(-1, -2).apply {
            bottomMargin = context.dp(if (kind == "task" || kind == "item") 4 else 14)
        })
    }
}
