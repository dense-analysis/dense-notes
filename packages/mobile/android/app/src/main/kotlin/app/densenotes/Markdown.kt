package app.densenotes

import android.annotation.SuppressLint
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.os.Build
import android.os.Bundle
import android.text.Editable
import android.text.Html
import android.text.InputFilter
import android.text.InputType
import android.text.TextUtils
import android.text.TextWatcher
import android.text.SpannableString
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.CharacterStyle
import android.text.style.ParagraphStyle
import android.text.style.StrikethroughSpan
import android.text.style.StyleSpan
import android.text.style.TypefaceSpan
import android.text.style.URLSpan
import android.view.ActionMode
import android.view.DragEvent
import android.view.Gravity
import android.view.KeyEvent
import android.view.Menu
import android.view.MenuItem
import android.view.MotionEvent
import android.view.View
import android.view.accessibility.AccessibilityNodeInfo
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputConnectionWrapper
import android.view.inputmethod.TextAttribute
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
import java.text.BreakIterator

// Convert semantic HTML via the same parser as desktop. Drop style spans from IMEs and drag/drop.
internal class MarkdownInput(context: Context) : EditText(context, null, 0, R.style.NoteField) {
    var enter: (() -> Boolean)? = null
    private var rich: InlineEditing? = null
    private var plainChange: ((String) -> Unit)? = null
    var document: MarkdownEditor? = null
    var listPrefix: (() -> String)? = null
    private var emptySelectionMenu: ActionMode? = null
    var selectedNote: String? = null
        private set(value) {
            if (field === value) return
            field = value
            if (value == null) emptySelectionMenu?.finish()
            document?.invalidate()
        }
    var pasting = false
        private set

    fun bind(value: String, cursor: Int, formatted: Boolean, headings: Boolean = false,
             selection: Boolean = false, changed: (String) -> Unit) {
        // A list split reuses this field and even the same Editable, so a
        // keyboard can continue typing in one batch. Retire the previous
        // block's spans and change callback before projecting the next.
        selectedNote = null
        rich?.detach()
        rich = null
        plainChange = null
        clearComposingText()
        if (formatted) {
            rich = InlineEditing(this, value, cursor.coerceIn(0, value.length), headings, changed)
            if (selection) rich?.styleBlocks()
        } else {
            text.replace(0, length(), value)
            setSelection(cursor.coerceIn(0, value.length))
            plainChange = changed
        }
    }

    fun sourceOffset(offset: Int) = rich?.sourceOffset(offset.coerceAtLeast(0)) ?: offset.coerceAtLeast(0)
    fun visibleOffset(offset: Int) = rich?.visibleOffset(offset.coerceAtLeast(0)) ?: offset.coerceIn(0, length())
    fun insertBreak() {
        rich?.insertBreak() ?: insertMarkdown("\n")
    }

    // A freshly attached field can receive posted events before it has
    // a text layout. Cursor positioning and handle placement need both.
    fun afterLayout(action: () -> Unit) {
        if (isLaidOut && !isLayoutRequested) post(action)
        else addOnLayoutChangeListener(object : OnLayoutChangeListener {
            override fun onLayoutChange(v: View, left: Int, top: Int, right: Int, bottom: Int,
                                        oldLeft: Int, oldTop: Int, oldRight: Int, oldBottom: Int) {
                removeOnLayoutChangeListener(this)
                post(action)
            }
        })
    }

    override fun onSelectionChanged(selStart: Int, selEnd: Int) {
        super.onSelectionChanged(selStart, selEnd)
        if (selectedNote != null && (selStart != 0 || selEnd != length())) selectedNote = null
        document?.selectionChanged(this)
    }

    override fun dispatchTouchEvent(event: MotionEvent): Boolean {
        // Tapping an empty field leaves both native offsets at zero, so
        // onSelectionChanged cannot tell that typing should now insert.
        if (event.actionMasked == MotionEvent.ACTION_DOWN && length() == 0) selectedNote = null
        return super.dispatchTouchEvent(event)
    }

    override fun onKeyShortcut(keyCode: Int, event: KeyEvent): Boolean {
        if (keyCode == KeyEvent.KEYCODE_A && event.hasModifiers(KeyEvent.META_CTRL_ON))
            return onTextContextMenuItem(android.R.id.selectAll)
        return super.onKeyShortcut(keyCode, event)
    }

    private fun enterLine(): Boolean {
        clearComposingText()
        return if (selectedNote != null) replaceNote("\n") else enter?.invoke() == true
    }

    private fun backspace(): Boolean {
        val inline = rich ?: return false
        if (selectionStart != 0 || selectionEnd != 0) return false
        return inline.clearHeading() || document?.backspace(this) == true
    }

    override fun onEditorAction(actionCode: Int) {
        if (inputType and InputType.TYPE_TEXT_FLAG_MULTI_LINE != 0 &&
            (actionCode == EditorInfo.IME_ACTION_NONE || actionCode == EditorInfo.IME_ACTION_UNSPECIFIED ||
                actionCode == EditorInfo.IME_ACTION_DONE) && enterLine()) return
        super.onEditorAction(actionCode)
    }

    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean {
        if (event.hasNoModifiers() && selectedNote != null &&
            (keyCode == KeyEvent.KEYCODE_DEL || keyCode == KeyEvent.KEYCODE_FORWARD_DEL)) return replaceNote("")
        if (keyCode == KeyEvent.KEYCODE_DEL && event.hasNoModifiers() && backspace()) return true
        if ((keyCode == KeyEvent.KEYCODE_ENTER || keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER) &&
            event.hasNoModifiers() && enterLine()) return true
        return super.onKeyDown(keyCode, event)
    }

    // TextView treats the matching key-up as a request to leave the field
    // or hide the keyboard for IME actions, even if we handled key-down.
    override fun onKeyUp(keyCode: Int, event: KeyEvent): Boolean {
        if ((keyCode == KeyEvent.KEYCODE_ENTER || keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER) &&
            event.hasNoModifiers()) return true
        return super.onKeyUp(keyCode, event)
    }

    // Some software keyboards commit a newline instead of sending Enter.
    // Keep paste, composing text and multi-line commits on the native path.
    override fun onCreateInputConnection(outAttrs: EditorInfo): InputConnection? {
        val connection = super.onCreateInputConnection(outAttrs) ?: return null
        return object : InputConnectionWrapper(connection, false) {
            override fun deleteSurroundingText(beforeLength: Int, afterLength: Int): Boolean {
                if (selectedNote != null && beforeLength + afterLength > 0) return replaceNote("")
                if (beforeLength == 1 && afterLength == 0 && backspace()) return true
                return super.deleteSurroundingText(beforeLength, afterLength)
            }

            override fun deleteSurroundingTextInCodePoints(beforeLength: Int, afterLength: Int): Boolean {
                if (selectedNote != null && beforeLength + afterLength > 0) return replaceNote("")
                if (beforeLength == 1 && afterLength == 0 && backspace()) return true
                return super.deleteSurroundingTextInCodePoints(beforeLength, afterLength)
            }

            private fun handleCommit(text: CharSequence?): Boolean {
                if (selectedNote != null && text != null) return replaceNote(text.toString())
                if (text?.length != 1 || text[0] != '\n') return false
                finishComposingText()
                return enterLine()
            }

            override fun commitText(text: CharSequence?, newCursorPosition: Int) =
                handleCommit(text) || super.commitText(text, newCursorPosition)

            override fun commitText(text: CharSequence, newCursorPosition: Int, textAttribute: TextAttribute?): Boolean {
                if (textAttribute == null || Build.VERSION.SDK_INT < 33) return commitText(text, newCursorPosition)
                return handleCommit(text) || super.commitText(text, newCursorPosition, textAttribute)
            }
        }
    }

    // Android normally hides Select all when the selected word fills
    // this EditText, even if it represents only one block of the note.
    // Give the platform command an early slot without clearing its menu.
    private val selectionActions = object : ActionMode.Callback {
        private fun offerSelectAll(menu: Menu): Boolean {
            if (document?.noteText.isNullOrEmpty() || selectedNote != null) return false
            val id = android.R.id.selectAll
            val current = menu.findItem(id)
            if (current != null && current.order == 1 && current.isVisible && current.isEnabled) return false
            if (current != null) menu.removeItem(id)
            menu.add(Menu.NONE, id, 1, android.R.string.selectAll).setShowAsAction(MenuItem.SHOW_AS_ACTION_IF_ROOM)
            return true
        }

        override fun onCreateActionMode(mode: ActionMode, menu: Menu): Boolean {
            // Wait until Android has finished selecting a word in the
            // focused block. Its asynchronous selection result still
            // uses offsets local to that block.
            post {
                if (hasSelection() && isFocused && selectedNote == null)
                    document?.expandSelection(this@MarkdownInput, handles = true)
            }
            if (length() == 0 && selectedNote != null) {
                // An empty paragraph or cell has no characters for native
                // handles. Still offer the normal whole-note operations.
                emptySelectionMenu = mode
                menu.add(Menu.NONE, android.R.id.cut, 0, android.R.string.cut)
                menu.add(Menu.NONE, android.R.id.copy, 1, android.R.string.copy)
            } else offerSelectAll(menu)
            return true
        }
        override fun onPrepareActionMode(mode: ActionMode, menu: Menu) = offerSelectAll(menu)
        override fun onActionItemClicked(mode: ActionMode, item: MenuItem) =
            (mode === emptySelectionMenu || item.itemId == android.R.id.selectAll) &&
                onTextContextMenuItem(item.itemId)
        override fun onDestroyActionMode(mode: ActionMode) {
            if (mode === emptySelectionMenu) {
                emptySelectionMenu = null
                selectedNote = null
            }
        }
    }

    init {
        showCaret()
        customSelectionActionModeCallback = selectionActions
        customInsertionActionModeCallback = selectionActions
        setOnFocusChangeListener { _, focused ->
            if (!focused) selectedNote = null
        }
        // Physical keys and composing keyboards can edit the Editable
        // directly. Handle whole-note replacement before the block watcher.
        addTextChangedListener(object : TextWatcher {
            private var replacing: String? = null
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {
                replacing = selectedNote?.takeIf { start == 0 && count == s?.length }
                selectedNote = null
            }
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
            override fun afterTextChanged(s: Editable) {
                val snapshot = replacing
                replacing = null
                if (snapshot != null) document?.replaceSelectedNote(this@MarkdownInput, snapshot, s.toString())
                else plainChange?.invoke(s.toString())
            }
        })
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

    fun selectWord() {
        if (length() == 0) return
        val word = BreakIterator.getWordInstance().apply { setText(this@MarkdownInput.text.toString()) }
        var at = selectionEnd.coerceIn(0, length() - 1)
        if (at > 0 && text[at].isWhitespace()) at--
        val from = word.preceding(at + 1).coerceAtLeast(0)
        val to = word.following(at).takeIf { it > from } ?: length()
        // The long press began on the rendered label. A second long click
        // on the EditText would wait for an ACTION_UP it never receives.
        // Request a real selection action after layout so Android supplies
        // the native drag handles and floating copy/cut menu.
        if (!isAttachedToWindow) {
            setSelection(from, to)
            return
        }
        val caret = selectionEnd
        afterLayout {
            if (!isAttachedToWindow || !isFocused || selectionEnd != caret || to > length()) return@afterLayout
            showSelection(from, to)
        }
    }

    fun showSelection(from: Int, to: Int) {
        val args = Bundle().apply {
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, from)
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, to)
        }
        if (!performAccessibilityAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, args)) setSelection(from, to)
    }

    fun selectDocument(showHandles: Boolean = false): Boolean {
        val page = document ?: return false
        if (page.noteText.isEmpty()) return false
        clearComposingText()
        page.expandSelection(this)
        if (length() > 0 && isAttachedToWindow && (showHandles || !hasSelection())) {
            // Android only opens a new floating menu when the range changes.
            if (selectionStart == 0 && selectionEnd == length()) setSelection(0)
            showSelection(0, length())
        } else if (length() > 0) {
            super.onTextContextMenuItem(android.R.id.selectAll)
        }
        if (!page.markdown) selectedNote = page.noteText
        if (length() == 0 && isAttachedToWindow && emptySelectionMenu == null) {
            startActionMode(selectionActions, ActionMode.TYPE_FLOATING)
        }
        return true
    }

    private fun replaceNote(value: String): Boolean {
        val snapshot = selectedNote ?: return false
        selectedNote = null
        document?.replaceSelectedNote(this, snapshot, value)
        return true
    }

    fun selectedClip(): ClipData? {
        val from = minOf(selectionStart, selectionEnd)
        val to = maxOf(selectionStart, selectionEnd)
        val note = selectedNote
        if (note != null && note != document?.noteText) return null
        if (from < 0 || from == to && note == null) return null
        val visible = text.substring(from, to)
        val label = "Dense Notes"
        val clip = if (document?.markdown == true) ClipData.newPlainText(label, visible) else {
            val source = note ?: rich?.selection(from, to)?.let { selected ->
                if (from == 0 && to == length()) listPrefix?.invoke().orEmpty() + selected else selected
            }
            if (source != null && source.contains("mermaid", ignoreCase = true)) {
                val image = Mobile.copyPNG(source)
                if (image != null && image.isNotEmpty()) return DiagramClipboard.image(context, image)
            }
            val html = if (source != null) Mobile.copyHTML(source)
                else "<pre><code>" + TextUtils.htmlEncode(visible) + "</code></pre>"
            val plain = if (note == null && text.getSpans(from, to, BlockMarker::class.java).isEmpty()) visible
                else Html.fromHtml(html, Html.FROM_HTML_MODE_COMPACT)
                .toString().trimEnd('\n')
            ClipData.newHtmlText(label, plain, html)
        }
        return clip.sensitive()
    }

    fun copySelection(cut: Boolean, write: (ClipData) -> Boolean): Boolean {
        val clip = selectedClip() ?: return false
        val from = minOf(selectionStart, selectionEnd)
        val to = maxOf(selectionStart, selectionEnd)
        if (!write(clip)) return false
        if (cut) {
            if (!replaceNote("")) text.delete(from, to)
        } else {
            selectedNote = null
            setSelection(to)
        }
        return true
    }

    override fun onTextContextMenuItem(id: Int): Boolean {
        if (id == android.R.id.undo || id == android.R.id.redo) {
            return document?.onHistory?.invoke(id == android.R.id.redo) == true
        }
        if (id == android.R.id.selectAll && document != null) return selectDocument()
        if (id == android.R.id.copy || id == android.R.id.cut) {
            return copySelection(id == android.R.id.cut, context::copyToClipboard)
        }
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
        if (content.isEmpty() || replaceNote(content)) return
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

// The parser omits blank lines. Keep the same paragraph gaps in a saved
// version as in the editable note.
internal fun String.blankLineStarts(from: Int, to: Int, leading: Boolean, trailing: Boolean): List<Int> {
    val lines = mutableListOf<Int>()
    if (leading && from < to) lines.add(from)
    for (i in from until to) {
        if (this[i] == '\n' && (i + 1 < to || trailing)) lines.add(i + 1)
    }
    return lines
}

// One native view per run of blank lines, with a distinct tap position per line.
@SuppressLint("ClickableViewAccessibility")
internal fun Context.blankLines(count: Int, edit: ((Int) -> Unit)? = null) = label("\n".repeat(count - 1), 17).apply {
    setLineSpacing(0f, 1.15f)
    if (edit == null) return@apply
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
    runs: JSONArray?, edit: ((Int) -> Unit)?, size: Int = 17, bold: Boolean = false
): TextView {
    val value = SpannableStringBuilder()
    val starts = mutableListOf<Pair<Int, Int>>()
    for (i in 0 until (runs?.length() ?: 0)) {
        val run = runs!!.getJSONObject(i)
        val start = value.length
        if (edit != null) starts.add(start to run.getInt("Start"))
        value.append(run.getString("Text"))
        fun span(style: CharacterStyle) = value.setSpan(style, start, value.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        run.styles(::span)
        run.optString("URL").takeIf { it.isNotEmpty() }?.let { span(URLSpan(it)) }
    }
    return label(value, size, bold = bold).apply {
        setLineSpacing(0f, 1.15f)
        if (edit == null) {
            setTextIsSelectable(true)
            return@apply
        }
        var release = -1
        setOnTouchListener { _, event ->
            if (event.actionMasked == MotionEvent.ACTION_DOWN || event.actionMasked == MotionEvent.ACTION_UP)
                release = getOffsetForPosition(event.x, event.y)
            if (event.actionMasked == MotionEvent.ACTION_CANCEL) release = -1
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
        // Long press edits even an all-link paragraph, without following it.
        setOnLongClickListener {
            val owner = generateSequence(parent) { it.parent }.filterIsInstance<MarkdownEditor>().firstOrNull()
            val offset = release.coerceIn(0, value.length)
            val run = starts.lastOrNull { it.first <= offset }
            edit(if (run == null) 0 else run.second + offset - run.first)
            owner?.selectWord()
            true
        }
    }
}

internal fun Context.table(
    block: JSONObject, selected: Cell?, field: MarkdownInput?, edit: ((Int, Int, Int) -> Unit)? = null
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
                richText(row.optJSONArray(j), edit?.let { action -> { offset -> action(i, j, offset) } }, 15, i == 0)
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

internal fun Context.formattedBlock(
    block: JSONObject, edit: ((Int) -> Unit)? = null, toggle: ((Int) -> Unit)? = null
): View {
    val kind = block.getString("Kind")
    val line = row()
    val depth = block.optInt("Depth").coerceIn(0, 8)
    line.setPadding(dp(depth * 16), 0, 0, 0)
    val runs = block.optJSONArray("Runs")
    if (edit != null) line.setOnClickListener { edit(block.getInt("Start")) }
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
                if (toggle == null) {
                    isEnabled = false
                    jumpDrawablesToCurrentState()
                } else setOnClickListener { toggle(block.getInt("Offset")) }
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
