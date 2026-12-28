package app.densenotes

import android.app.AlertDialog
import android.app.Dialog
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Rect
import android.graphics.Typeface
import android.os.Build
import android.text.InputType
import android.view.DragEvent
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.CheckBox
import android.widget.LinearLayout
import mobile.Client
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

// Keep a single Markdown document. Only the touched block becomes an EditText.
// No serialization of rendered views, so untouched source survives exactly.
internal class MarkdownEditor(
    context: Context, initial: String, private val client: Client? = null, private val changed: (String) -> Unit
) : LinearLayout(context) {
    private var source = initial
    private var active: MarkdownInput? = null
    private var remembered = 0
    private var activeStart = 0
    private var activeEnd = 0
    private var activeList: String? = null
    private var selecting = false
    private var selectionStarted = false
    private var backspaceLimit = 0
    private var deferredBlockBreak = false
    private val keyboard = context.getSystemService(InputMethodManager::class.java)
    private val formatting = Formatting(context, ::format)
    val toolbar get() = formatting.view
    var onHistory: ((redo: Boolean) -> Boolean)? = null
    private var tableCell: Cell? = null
    private var tableStart = 0
    private var tableEnd = 0
    private var removal: AlertDialog? = null
    private var viewer: Dialog? = null
    private var previews = mutableMapOf<Pair<String, Int>, MediaPreview>()
    private data class Bounds(val start: Int, val end: Int = start)
    private val dropPoints = mutableListOf<() -> Bounds>()
    private var insertionLine: Int? = null
    private val insertionPaint = Paint().apply { color = blue; strokeWidth = context.dp(3).toFloat() }
    val insertionPoint get() = when {
        tableCell != null -> tableEnd
        active != null -> caret
        else -> source.length
    }

    var markdown = false
        private set
    val caret: Int
        get() {
            val field = active ?: return remembered.coerceIn(0, source.length)
            val pos = field.sourceOffset(field.selectionEnd)
            val cell = tableCell
            if (cell != null) {
                val grid = Grid.read(source.substring(tableStart, tableEnd))
                if (grid != null) {
                    val extra = grid.value(cell).take(pos).count { it == '|' }
                    return (tableStart + grid.start(cell.row, cell.col) + pos + extra).coerceAtMost(tableEnd)
                }
            }
            return (activeStart + pos).coerceIn(0, source.length)
        }

    init {
        orientation = VERTICAL
        display()
    }

    fun replace(value: String, cursor: Int? = null) {
        source = value
        remembered = (cursor ?: remembered).coerceIn(0, source.length)
        // History and sync replace the document. Leave pending edits from an
        // old input connection bound to the old field.
        display(cursor?.let { remembered })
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
        if (markdown || active == null || source.isBlank() || removal != null) return
        remembered = caret
        display()
    }

    fun keyboardHidden() {
        // Hiding the keyboard to see more of a selection must not dismiss
        // the platform's handles and copy/cut menu along with it.
        if (active?.hasSelection() != true && active?.selectedNote == null) finishBlock()
    }

    override fun onDetachedFromWindow() {
        removal?.dismiss()
        viewer?.dismiss()
        super.onDetachedFromWindow()
    }

    fun dropPoint(parent: View, event: DragEvent): Int {
        val origin = IntArray(2)
        val target = IntArray(2)
        parent.getLocationInWindow(origin)
        active?.let { field ->
            field.getLocationInWindow(target)
            val y = event.y + origin[1] - target[1]
            if (y in 0f..field.height.toFloat()) {
                if (tableCell != null) return tableEnd
                val offset = field.getOffsetForPosition(event.x + origin[0] - target[0], y)
                return (activeStart + field.sourceOffset(offset)).coerceIn(0, source.length)
            }
        }
        getLocationInWindow(target)
        val y = event.y + origin[1] - target[1]
        for (i in dropPoints.indices) {
            if (y <= getChildAt(i).bottom) return dropPoints[i]().end
        }
        return source.length
    }

    val noteText get() = source

    fun selectWord() {
        val field = active ?: return
        expandSelection(field)
        field.selectWord()
    }

    // Android's selection handles are confined to a single EditText.
    // Give the handles the whole document while dragging.
    fun expandSelection(field: MarkdownInput, handles: Boolean = false) {
        if (field !== active || markdown || selecting || tableCell != null || deferredBlockBreak ||
            !field.isAttachedToWindow || activeStart == 0 && activeEnd == source.length) return
        val from = activeStart + field.sourceOffset(field.selectionStart)
        val to = activeStart + field.sourceOffset(field.selectionEnd)
        // A native word selection can still deliver a delayed result at
        // the old block offsets. Leave it attached to the retired field.
        display(to.coerceAtMost(source.length), reuse = field.takeUnless { handles }, selection = true)
        val target = active ?: return
        if (handles) target.afterLayout {
            if (target === active && selecting && target.isFocused && !target.hasSelection())
                target.showSelection(target.visibleOffset(from), target.visibleOffset(to))
        }
    }

    fun selectionChanged(field: MarkdownInput) {
        if (field !== active || !selecting) return
        if (field.hasSelection()) {
            selectionStarted = true
        } else if (selectionStarted) {
            // The selection may be moving or the IME may be replacing it.
            // Wait for the final caret and the text watcher's source update.
            field.post {
                if (field === active && selecting && !field.hasSelection()) display(caret, reuse = field)
            }
        }
        showTools()
    }

    private fun showTools() {
        if (tableCell != null) return
        val field = active
        val kind = when {
            field == null || markdown || activeStart > source.length -> ""
            selecting -> {
                // Use the spans already drawn in this field. Dragging a
                // handle should not reparse the note on every movement.
                val at = minOf(field.selectionStart, field.selectionEnd).coerceAtLeast(0)
                val line = field.text.lastIndexOf('\n', at - 1) + 1
                when (field.text.getSpans(line, line, BlockMarker::class.java).firstOrNull()?.kind) {
                    "task" -> "checklist"
                    "item" -> "item"
                    else -> ""
                }
            }
            activeList != null -> activeList!!
            else -> {
                // A freshly typed marker may still be in a plain paragraph.
                val first = source.getOrNull(activeStart)
                if (first != null && (first in " \t>-+*" || first.isDigit()))
                    Mobile.listAt(source, activeStart.toLong()) else ""
            }
        }
        formatting.normal(kind)
    }

    // The note menu also works before any block has been tapped. Let
    // the popup close and the focused field lay out before showing handles.
    fun selectAll() {
        if (source.isEmpty()) return
        if (active == null) display(caret)
        val field = active ?: return
        if (!field.isAttachedToWindow) {
            field.selectDocument()
            return
        }
        val snapshot = source
        field.requestFocus()
        field.afterLayout {
            if (field === active && field.isAttachedToWindow && field.isFocused && source == snapshot)
                field.selectDocument(showHandles = true)
        }
    }

    fun replaceSelectedNote(field: MarkdownInput, snapshot: String, value: String) {
        if (field !== active || snapshot != source) return
        update(value)
        display(value.length)
    }

    override fun dispatchDraw(canvas: Canvas) {
        super.dispatchDraw(canvas)
        if (!selecting && active?.selectedNote != null) canvas.drawColor(0x33086dd6)
        insertionLine?.toFloat()?.let { canvas.drawLine(0f, it, width.toFloat(), it, insertionPaint) }
    }

    // Match the indicator to an actual source boundary. Never split a
    // picture, a table cell, or a diagram at the pointer's pixel position.
    private fun imageDrop(y: Float): Pair<Int, Int> {
        for (i in dropPoints.indices) {
            val view = getChildAt(i)
            if (y <= view.top + view.height / 2f) return dropPoints[i]().start to view.top
            if (y <= view.bottom) return dropPoints[i]().end to view.bottom
        }
        return source.length to getChildAt(dropPoints.lastIndex).bottom
    }

    private fun imageEdits(from: Int): ImageEdits {
        val snapshot = source
        fun commit(edit: String): Boolean {
            if (source != snapshot) {
                context.message("The note changed. Review the image and try again.")
                return false
            }
            val result = JSONObject(edit)
            val text = result.getString("Text")
            if (text == source) return false
            remembered = result.getInt("Start")
            update(text)
            display()
            return true
        }
        return ImageEdits(resize = { percent ->
            commit(Mobile.resizeImage(snapshot, from.toLong(), percent.toLong()))
        }, move = { y, finish ->
            val target = if (y == null || dropPoints.isEmpty()) null else imageDrop(y)
            insertionLine = if (finish || source != snapshot) null else target?.second
            invalidate()
            if (finish && target != null) {
                commit(Mobile.moveImage(snapshot, from.toLong(), target.first.toLong()))
            } else if (insertionLine != null && y != null) {
                val margin = context.dp(28)
                val at = y.toInt().coerceIn(0, height)
                requestRectangleOnScreen(Rect(0, at - margin, width, at + margin), true)
            }
        })
    }

    fun insertImages(paths: List<String>, offset: Int, reveal: Boolean = false) {
        var next = source
        var position = offset
        for (path in paths) {
            val edit = JSONObject(Mobile.insertImage(next, position.toLong(), path))
            next = edit.getString("Text")
            position = edit.getInt("End")
        }
        update(next)
        remembered = position
        display(if (markdown) position else null, revealImage = if (reveal) paths.firstOrNull() else null)
    }

    // Android 9 and 10 do not expose keyboard visibility via WindowInsets.
    override fun dispatchKeyEventPreIme(event: KeyEvent): Boolean {
        if (Build.VERSION.SDK_INT < 30 && event.keyCode == KeyEvent.KEYCODE_BACK &&
            event.action == KeyEvent.ACTION_UP && !event.isCanceled) post { keyboardHidden() }
        return super.dispatchKeyEventPreIme(event)
    }

    private fun update(value: String) {
        source = value
        changed(value)
    }

    // Parsing omits empty lines. Show each one, including the first paragraph
    // separator. Replace only the tapped line (or trailing append line) by a field.
    private fun gap(from: Int, to: Int, cursor: Int?, current: (Int) -> Int,
                    reuse: MarkdownInput?, leading: Boolean = false, trailing: Boolean = false, append: Boolean = false) {
        val lines = source.blankLineStarts(from, to, leading, trailing)
        val count = if (append && lines.isNotEmpty()) lines.size - 1 else lines.size
        fun blanks(first: Int, end: Int) {
            if (first >= end) return
            dropPoints.add { Bounds(current(lines[first])) }
            addView(context.blankLines(end - first) { display(current(lines[first + it])) }, LayoutParams(-1, -2))
        }
        if (cursor == null) {
            blanks(0, count)
        } else {
            val at = lines.indexOfLast { it <= cursor }.coerceAtLeast(0)
            blanks(0, at)
            dropPoints.add { Bounds(cursor) }
            input(cursor, cursor, cursor, reuse)
            blanks(at + 1, count)
        }
    }

    private fun display(cursor: Int? = null, append: Boolean = false, target: Cell? = null,
                        reuse: MarkdownInput? = null, selection: Boolean = false, revealImage: String? = null) {
        // Build beside the old blocks. Splitting or joining lines moves
        // the same focused field. When a different field is needed
        // (e.g. Tab in a table), hand it focus *before* detaching the old
        // one so the input method never sees a window without an editor.
        val oldCount = childCount
        val previous = active
        selecting = selection
        selectionStarted = false
        render(cursor, append, target, reuse, revealImage)
        showTools()
        if (previous !== active) previous?.document = null
        if (cursor != null || append) active?.let { focus(it, previous != null && previous !== it) }
        val remove = oldCount - if (reuse != null && active === reuse) 1 else 0
        if (remove > 0) removeViews(0, remove)
    }

    private fun render(cursor: Int?, append: Boolean, target: Cell?, reuse: MarkdownInput?, revealImage: String?) {
        active = null
        backspaceLimit = 0
        deferredBlockBreak = false
        tableCell = null
        activeList = null
        insertionLine = null
        dropPoints.clear()
        val blocks = if (markdown || selecting || source.isBlank()) JSONArray() else JSONArray(Mobile.parse(source))
        // The formatted view already has a tappable margin for adding a
        // paragraph. Leave scroll room when a field replaces that space.
        setPadding(0, context.dp(12), 0, context.dp(if (append || blocks.length() == 0) 80 else 12))
        if (blocks.length() == 0) {
            if (source.isBlank()) previews.clear()
            input(0, source.length, cursor, reuse, full = true)
            return
        }

        // Siblings keep their original parsed offsets while the user types.
        // Adjust only offsets following the live edit before resolving a tap.
        val previousPreviews = previews
        previews = mutableMapOf()
        val parsedLength = source.length
        val pixels = blocks.previewPixels()
        fun cached(key: String): MediaPreview {
            val id = key to pixels
            return previews.getOrPut(id) { previousPreviews[id] ?: MediaPreview() }
        }
        // The append field starts at the last block's end. Shifting that
        // boundary would include the new paragraph when removing an image.
        fun current(offset: Int) = if (!append && active != null && offset >= activeEnd)
            offset + source.length - parsedLength else offset
        val focus = cursor?.let {
            val indices = 0 until blocks.length()
            indices.firstOrNull { i ->
                val block = blocks.getJSONObject(i)
                cursor in block.getInt("Start")..block.getInt("End")
            }
        }
        // Leaving a list with Enter puts the caret on a blank line,
        // outside the parsed blocks. Keep the new field between its neighbors.
        val selectedGap = if (cursor != null && focus == null) {
            (0 until blocks.length()).firstOrNull { cursor < blocks.getJSONObject(it).getInt("Start") } ?: blocks.length()
        } else null
        // Keep standalone previews on their own lines. A GFM table also
        // consumes the following text as a row without a blank separator.
        val prior = blocks.optJSONObject((focus ?: selectedGap ?: blocks.length()) - 1)
        backspaceLimit = when (prior?.getString("Kind")) {
            "table" -> prior.getInt("End") + 2
            "image", "mermaid", "code" -> prior.getInt("End") + 1
            else -> 0
        }
        var previous = 0
        for (index in 0 until blocks.length()) {
            val block = blocks.getJSONObject(index)
            val start = block.getInt("Start")
            val end = block.getInt("End")
            gap(previous, start, cursor.takeIf { index == selectedGap }, ::current, reuse, leading = index == 0)
            previous = end
            val kind = block.getString("Kind")
            // A restored caret at a block boundary needs a paragraph even if
            // the following block is a picture or grid with no text at that spot.
            val beforeBlock = index == focus && target == null &&
                (kind == "image" && client != null || kind == "table" && cursor == start)
            if (beforeBlock) {
                dropPoints.add { Bounds(start) }
                input(start, start, start, reuse, beforeBlock = true)
            }
            dropPoints.add { Bounds(current(start), current(end).coerceIn(0, source.length)) }
            if (kind == "image" && client != null) {
                val path = block.getString("Image")
                val width = block.getInt("Width")
                addView(context.mediaBlock("View image", width, pixels, { client.thumbnail(path) },
                    begin = { imageEdits(current(start)) }, cache = cached("image/$path"), reveal = path == revealImage) { zoom ->
                    val snapshot = source
                    val from = current(start)
                    val to = current(end)
                    fun commit(text: String) {
                        if (!isAttachedToWindow) return
                        if (source != snapshot) {
                            context.message("The note changed. Review the image and try again.")
                            return
                        }
                        update(text)
                        display()
                    }
                    viewer = context.mediaDialog("Image", zoom, { client.image(path) }, remove = {
                        commit(snapshot.removeRange(from, to))
                    })
                })
                continue
            }
            if (kind == "mermaid" && index != focus) {
                val run = block.getJSONArray("Runs").getJSONObject(0)
                val diagram = run.getString("Text")
                val render = { Mobile.diagram(diagram) }
                val offset = run.getInt("Start").coerceIn(start, end)
                val edit = { display(current(offset)) }
                addView(context.mediaBlock("View Mermaid diagram", 100, pixels, render, diagram, edit,
                    cache = cached("mermaid/$diagram")) { zoom ->
                    val snapshot = source
                    val position = current(offset)
                    viewer = context.mediaDialog("Mermaid diagram", zoom, render, edit = {
                        if (source == snapshot && isAttachedToWindow) display(position)
                    })
                })
                continue
            }
            if (block.getString("Kind") == "table") {
                val grid = Grid.read(source.substring(start, end))
                if (grid != null) {
                    val selected = if (cursor != null && index == focus && !beforeBlock) target ?: grid.at(cursor - start) else null
                    val field = selected?.let { cellInput(start, end, grid, it) }
                    addView(context.table(block, selected, field) { row, col, offset ->
                        display(current(start), target = grid.cellAt(row, col, offset - start))
                    })
                    continue
                }
                if (index != focus || beforeBlock) {
                    addView(context.table(block, null, null) { _, _, offset ->
                        display(current(offset.coerceIn(start, end)))
                    })
                    continue
                }
            }
            if (cursor != null && index == focus) {
                // The live field keeps a native bullet or checkbox beside it.
                val prefix = if (kind == "task" || kind == "item") block.getInt("Prefix") else 0
                input(start + prefix, end, cursor, reuse, block = block.takeIf { prefix > 0 },
                    literal = kind == "code" || kind == "mermaid" || kind == "table")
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
        gap(previous, source.length, cursor.takeIf { selectedGap == blocks.length() }, ::current, reuse,
            trailing = true, append = append)
        if (append) {
            // Delay the separator until text is actually entered.
            val separator = when {
                source.endsWith("\n\n") -> ""
                source.endsWith("\n") -> "\n"
                else -> "\n\n"
            }
            input(source.length, source.length, source.length, reuse, full = true, separator = separator)
        } else {
            addView(View(context).apply {
                minimumHeight = context.dp(96)
                contentDescription = "Add a paragraph"
                setOnClickListener { display(append = true) }
            }, LayoutParams(-1, -2, 1f))
        }
    }

    private fun input(start: Int, end: Int, cursor: Int?, reuse: MarkdownInput?, full: Boolean = false, separator: String = "",
                      block: JSONObject? = null, literal: Boolean = false, beforeBlock: Boolean = false) {
        val after = source.substring(end)
        val kind = block?.getString("Kind")
        activeList = when (kind) {
            "task" -> "checklist"
            "item" -> "item"
            else -> null
        }
        // A bare marker needs a separator only once it has a label.
        val needsSpace = when (kind) {
            "task" -> start == block.getInt("Offset") + 2
            "item" -> start == end && !source[start - 1].isWhitespace()
            else -> false
        }
        deferredBlockBreak = beforeBlock
        activeStart = start + separator.length
        activeEnd = end
        val field = reuse ?: MarkdownInput(context).apply {
            document = this@MarkdownEditor
            // A paragraph can span several screens. Reveal only the caret
            // after layout, while still handing the keyboard over immediately.
            revealOnFocusHint = false
            background = null
            pad(0, 0)
            setTextColor(ink)
            setHintTextColor(neutral)
            gravity = Gravity.TOP or Gravity.START
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE or
                InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
            imeOptions = EditorInfo.IME_ACTION_NONE or EditorInfo.IME_FLAG_NO_ENTER_ACTION or
                EditorInfo.IME_FLAG_NO_FULLSCREEN
            setLineSpacing(0f, 1.15f)
            enter = { active === this && applyFormat("enter") }
        }
        field.apply {
            hint = if (markdown) "Write in Markdown…" else "Write a note…"
            typeface = if (markdown || literal) Typeface.MONOSPACE else Typeface.DEFAULT
            textSize = if (markdown || literal) 16f else 17f
            minLines = if (full) 5 else 1
            showTaskCompletion(false)
            listPrefix = block?.let { entry -> { source.substring(entry.getInt("Start"), activeStart) } }
            bind(source.substring(start, end), (cursor ?: remembered) - start, !markdown && !literal,
                headings = block == null && !selecting, selection = selecting) { raw ->
                if (active === this) {
                    val left = if (raw.isEmpty()) "" else if (needsSpace) " " else separator
                    if (needsSpace) activeStart = start + left.length
                    deferredBlockBreak = beforeBlock && raw.isBlank()
                    val right = if (beforeBlock && !deferredBlockBreak) "\n\n" else ""
                    update(source.take(start) + left + raw + right + after)
                    if (activeList == null) showTools()
                }
            }
        }
        active = field
        val list = kind == "task" || kind == "item"
        val item = if (reuse == null) context.row().apply { fill(field) } else field.parent as LinearLayout
        if (item.childCount > 1) item.removeViewAt(0)
        item.setPadding(context.dp((block?.optInt("Depth") ?: 0).coerceIn(0, 8) * 16), 0, 0, 0)
        if (list) {
            field.hint = "List item"
            if (kind == "item") item.addView(context.label(block.getString("Marker") + "  ", 17), 0)
            else item.addView(CheckBox(context).apply {
                contentDescription = "Check item"
                isChecked = block.getBoolean("Checked")
                field.showTaskCompletion(isChecked)
                setOnClickListener {
                    field.showTaskCompletion(isChecked)
                    if (field.selectedNote != null) field.setSelection(field.length())
                    update(Mobile.toggle(source, block.getLong("Offset")))
                }
            }, 0)
        }
        item.layoutParams = LayoutParams(-1, -2, if (full) 1f else 0f).apply {
            bottomMargin = context.dp(if (list) 4 else 14)
        }
        if (reuse == null) addView(item) else bringChildToFront(item)
    }

    private fun focus(field: MarkdownInput, handoff: Boolean) {
        val pending = !field.isAttachedToWindow || !field.requestFocus()
        // On Android 9, detaching the served view cancels even a pending
        // change of focus. Ask the IME to serve the new field synchronously
        // while both are attached. Retry after layout if necessary.
        val requested = handoff && !pending && keyboard.showSoftInput(field, InputMethodManager.SHOW_IMPLICIT)
        field.afterLayout {
            if (active === field && field.isAttachedToWindow && (field.isFocused || pending && field.requestFocus())) {
                field.bringPointIntoView(field.selectionEnd)
                if (!requested) keyboard.showSoftInput(field, InputMethodManager.SHOW_IMPLICIT)
            }
        }
    }

    private fun format(action: String) {
        if (action == "done") {
            keyboard.hideSoftInputFromWindow(windowToken, 0)
            finishBlock()
        } else if (tableCell != null) {
            editTable(action)
        } else {
            if (active == null) display(append = true)
            applyFormat(action)
        }
    }

    fun backspace(field: MarkdownInput): Boolean {
        if (field !== active || markdown || tableCell != null || deferredBlockBreak) return false
        val at = activeStart.coerceAtMost(source.length)
        if (at <= backspaceLimit) return false
        // The empty "Add a paragraph" field can start beyond the saved
        // text. Return to the last line without committing its separator.
        if (activeStart > at && !source.endsWith('\n')) {
            display(at, reuse = field)
            return true
        }
        val result = JSONObject(Mobile.format(source, at.toLong(), at.toLong(), "backspace"))
        val text = result.getString("Text")
        if (text == source) return false
        update(text)
        display(result.getInt("Start"), reuse = field)
        return true
    }

    private fun applyFormat(action: String): Boolean {
        val field = active ?: return false
        // A new paragraph's separator is deferred until the first edit.
        var value = source.padEnd(activeStart, '\n')
        // Like typing into an empty paragraph above a grid or picture,
        // give a toolbar insertion room before the next block.
        if (deferredBlockBreak && action != "enter") {
            val at = activeStart + field.sourceOffset(field.length())
            value = value.replaceRange(at, at, "\n\n")
        }
        val left = activeStart + field.sourceOffset(field.selectionStart)
        val right = activeStart + field.sourceOffset(field.selectionEnd)
        val command = if (markdown && action == "enter") "sourceEnter" else action
        val result = JSONObject(Mobile.format(value, left.toLong(), right.toLong(), command))
        val text = result.getString("Text")
        if (text == value) {
            if (action != "enter") return false
            field.insertBreak()
            return true
        }
        val start = result.getInt("Start")
        val end = result.getInt("End")
        update(text)
        display(start, reuse = field, selection = selecting && start != end)
        active?.let {
            if (tableCell == null) it.setSelection(it.visibleOffset(start - activeStart), it.visibleOffset(end - activeStart))
        }
        return true
    }

    private fun cellInput(start: Int, end: Int, grid: Grid, cell: Cell): MarkdownInput {
        tableCell = cell
        tableStart = start
        tableEnd = end
        activeEnd = end
        activeStart = start + grid.start(cell.row, cell.col)
        formatting.table(cell, grid.columns)
        val before = source.substring(0, start)
        val after = source.substring(end)
        val field = MarkdownInput(context).apply {
            document = this@MarkdownEditor
            setSingleLine(true)
            imeOptions = EditorInfo.IME_ACTION_NEXT or EditorInfo.IME_FLAG_NO_FULLSCREEN
            textSize = 15f
            setTextColor(ink)
            if (cell.row == 0) typeface = Typeface.DEFAULT_BOLD
            enter = { active === this && editTable("next") }
            setOnEditorActionListener { _, action, _ ->
                action == EditorInfo.IME_ACTION_NEXT && active === this && editTable("next")
            }
            setOnKeyListener { _, code, event ->
                code == KeyEvent.KEYCODE_TAB && event.action == KeyEvent.ACTION_DOWN &&
                    !event.isShiftPressed && active === this && editTable("next")
            }
            bind(grid.value(cell), cell.caret, true) { raw ->
                if (active === this) {
                    val table = grid.edited(cell, "set", raw)
                    tableEnd = start + table.length
                    update(before + table + after)
                }
            }
        }
        active = field
        return field
    }

    internal fun editTable(action: String): Boolean {
        val cell = tableCell ?: return false
        val snapshot = source
        val field = active
        val start = tableStart
        val end = tableEnd
        val grid = Grid.read(snapshot.substring(start, end)) ?: return false
        if (action == "next" && cell.col + 1 < grid.columns) {
            display(tableStart, target = Cell(cell.row, cell.col + 1))
            return true
        }
        if (action == "next" && cell.row + 1 < grid.rows) {
            display(tableStart, target = Cell(cell.row + 1, 0))
            return true
        }
        val target = when (action) {
            "addRow" -> Cell(cell.row + 1, cell.col)
            "addColumn" -> Cell(cell.row, cell.col + 1)
            "removeRow" -> Cell(minOf(cell.row, grid.rows - 2), cell.col)
            "removeColumn" -> Cell(cell.row, minOf(cell.col, grid.columns - 2))
            "next" -> Cell(cell.row + 1, 0)
            else -> return false
        }
        fun apply() {
            if (source != snapshot || active !== field) {
                context.message("The table changed. Review the cells and try again.")
                return
            }
            val table = grid.edited(cell, if (action == "next") "addRow" else action)
            if (table == grid.source) return
            update(snapshot.replaceRange(start, end, table))
            display(start, target = target)
        }
        val row = action == "removeRow"
        if ((row || action == "removeColumn") && grid.populated(cell, row)) {
            removal = AlertDialog.Builder(context).setTitle(if (row) "Remove this row?" else "Remove this column?")
                .setMessage("This will remove the text in these cells.")
                .setNegativeButton("Cancel", null)
                .setOnDismissListener { removal = null }
                .setPositiveButton("Remove") { _, _ -> apply() }.privateDialog().apply { show() }
        } else apply()
        return true
    }
}
