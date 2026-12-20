package app.densenotes

import android.app.AlertDialog
import android.content.Context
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
    private val keyboard = context.getSystemService(InputMethodManager::class.java)
    private val formatting = Formatting(context, ::format)
    val toolbar get() = formatting.view
    private var tableCell: Cell? = null
    private var tableStart = 0
    private var tableEnd = 0
    private var removal: AlertDialog? = null
    private var viewer: AlertDialog? = null
    private val dropPoints = mutableListOf<() -> Int>()
    var pickImage: (() -> Unit)? = null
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
            val pos = field.selectionEnd.coerceAtLeast(0)
            val cell = tableCell
            if (cell != null) {
                val grid = Grid.read(source.substring(tableStart, tableEnd))
                if (grid != null) {
                    val extra = field.text.take(pos).count { it == '|' }
                    return (tableStart + grid.start(cell.row, cell.col) + pos + extra).coerceAtMost(tableEnd)
                }
            }
            return (activeStart + pos).coerceIn(0, source.length)
        }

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
        if (markdown || active == null || source.isBlank() || removal != null) return
        remembered = caret
        display()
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
                return (activeStart + offset).coerceIn(0, source.length)
            }
        }
        getLocationInWindow(target)
        val y = event.y + origin[1] - target[1]
        for (i in dropPoints.indices) {
            if (y <= getChildAt(i).bottom) return dropPoints[i]()
        }
        return source.length
    }

    fun insertImages(paths: List<String>, offset: Int) {
        var next = source
        var position = offset
        for (path in paths) {
            val edit = JSONObject(Mobile.insertImage(next, position.toLong(), path))
            next = edit.getString("Text")
            position = edit.getInt("End")
        }
        update(next)
        remembered = position
        display(if (markdown) position else null)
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

    private fun display(cursor: Int? = null, append: Boolean = false, target: Cell? = null) {
        active = null
        tableCell = null
        formatting.normal()
        dropPoints.clear()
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
        val pictures = (0 until blocks.length()).count {
            val kind = blocks.getJSONObject(it).getString("Kind")
            kind == "image" || kind == "mermaid"
        }
        val pixels = (8_000_000 / pictures.coerceAtLeast(1)).coerceIn(1, 1_048_576)
        fun current(offset: Int) = if (active != null && offset >= activeEnd)
            offset + source.length - parsedLength else offset
        val focus = cursor?.let {
            val indices = 0 until blocks.length()
            indices.firstOrNull { i ->
                val block = blocks.getJSONObject(i)
                cursor in block.getInt("Start")..block.getInt("End")
            }
        }
        // Enter on an empty list item leaves the caret on a blank line,
        // outside the parsed blocks. Keep the new field between its neighbors.
        val gap = if (cursor != null && focus == null) {
            (0 until blocks.length()).firstOrNull { cursor < blocks.getJSONObject(it).getInt("Start") } ?: blocks.length()
        } else null
        for (index in 0 until blocks.length()) {
            val block = blocks.getJSONObject(index)
            val start = block.getInt("Start")
            val end = block.getInt("End")
            if (cursor != null && index == gap) {
                dropPoints.add { cursor }
                input(cursor, cursor, cursor)
            }
            dropPoints.add { current(end).coerceIn(0, source.length) }
            val kind = block.getString("Kind")
            if (kind == "image" && client != null) {
                val path = block.getString("Image")
                val width = block.getInt("Width")
                addView(context.mediaBlock("View image", width, pixels, { client.thumbnail(path) }) {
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
                    viewer = context.mediaDialog("Image", width, { client.image(path) }, resize = {
                        val edit = JSONObject(Mobile.resizeImage(snapshot, from.toLong(), it.toLong()))
                        commit(edit.getString("Text"))
                    }, remove = {
                        removal = AlertDialog.Builder(context).setTitle("Remove image from this note?")
                            .setNegativeButton("Cancel", null)
                            .setOnDismissListener { removal = null }
                            .setPositiveButton("Remove") { _, _ -> commit(snapshot.removeRange(from, to)) }.show()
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
                addView(context.mediaBlock("View Mermaid diagram", 100, pixels, render, diagram, edit) {
                    val snapshot = source
                    val position = current(offset)
                    viewer = context.mediaDialog("Mermaid diagram", 100, render, edit = {
                        if (source == snapshot && isAttachedToWindow) display(position)
                    })
                })
                continue
            }
            if (block.getString("Kind") == "table") {
                val grid = Grid.read(source.substring(start, end))
                if (grid != null) {
                    val selected = if (cursor != null && index == focus) target ?: grid.at(cursor - start) else null
                    val field = selected?.let { cellInput(start, end, grid, it) }
                    addView(context.table(block, selected, field) { row, col, offset ->
                        val position = (offset - start - grid.start(row, col)).coerceAtLeast(0)
                        display(current(start), target = Cell(row, col, position))
                    })
                    continue
                }
                if (index != focus) {
                    addView(context.table(block, null, null) { _, _, offset ->
                        display(current(offset.coerceIn(start, end)))
                    })
                    continue
                }
            }
            if (cursor != null && index == focus) {
                val task = block.getInt("Offset")
                if (block.getString("Kind") == "task" && task + 3 <= end &&
                    source[task + 2] in " \t" && block.getString("Marker") == "•") {
                    input(task + 3, end, cursor, task = block)
                } else input(start, end, cursor)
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
        if (cursor != null && gap == blocks.length()) input(cursor, cursor, cursor)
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

    private fun input(start: Int, end: Int, cursor: Int?, full: Boolean = false, separator: String = "",
                      task: JSONObject? = null) {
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
            enter = { active === this && applyFormat("enter") }
            watch {
                if (active === this) update(source.take(start) + (if (text.isEmpty()) "" else separator) + text + after)
            }
        }
        active = field
        val item = if (task == null) field else context.row().apply {
            setPadding(context.dp(task.getInt("Depth").coerceIn(0, 8) * 16), 0, 0, 0)
            addView(CheckBox(context).apply {
                contentDescription = "Check item"
                isChecked = task.getBoolean("Checked")
                setOnClickListener { update(Mobile.toggle(source, task.getLong("Offset"))) }
            })
            fill(field)
        }
        if (task != null) field.hint = "List item"
        addView(item, LayoutParams(-1, -2, if (full) 1f else 0f).apply {
            bottomMargin = context.dp(if (task != null) 4 else 14)
        })
        if (cursor != null) focus(field)
    }

    private fun focus(field: MarkdownInput) {
        field.post {
            if (active === field && field.isAttachedToWindow) {
                field.requestFocus()
                field.requestRectangleOnScreen(Rect(0, 0, field.width, field.height))
                field.bringPointIntoView(field.selectionEnd)
                keyboard.showSoftInput(field, InputMethodManager.SHOW_IMPLICIT)
            }
        }
    }

    private fun format(action: String) {
        if (action == "image") {
            pickImage?.invoke()
        } else if (action == "done") {
            keyboard.hideSoftInputFromWindow(windowToken, 0)
            finishBlock()
        } else if (tableCell != null) {
            editTable(action)
        } else {
            if (active == null) display(append = true)
            applyFormat(action)
        }
    }

    private fun applyFormat(action: String): Boolean {
        val field = active ?: return false
        // A new paragraph's separator is deferred until the first edit.
        val value = source.padEnd(activeStart, '\n')
        val left = activeStart + field.selectionStart.coerceAtLeast(0)
        val right = activeStart + field.selectionEnd.coerceAtLeast(0)
        val result = JSONObject(Mobile.format(value, left.toLong(), right.toLong(), action))
        val text = result.getString("Text")
        if (text == value) return false
        val start = result.getInt("Start")
        val end = result.getInt("End")
        update(text)
        if (action == "mermaid" && !markdown) {
            remembered = start
            keyboard.hideSoftInputFromWindow(windowToken, 0)
            display()
            return true
        }
        display(start)
        active?.let {
            if (tableCell == null) it.setSelection((start - activeStart).coerceIn(0, it.length()),
                (end - activeStart).coerceIn(0, it.length()))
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
            setSingleLine(true)
            imeOptions = EditorInfo.IME_ACTION_NEXT
            textSize = 15f
            setTextColor(ink)
            if (cell.row == 0) typeface = Typeface.DEFAULT_BOLD
            setText(grid.value(cell))
            setSelection(cell.caret.coerceIn(0, length()))
            enter = { active === this && editTable("next") }
            setOnEditorActionListener { _, action, _ ->
                action == EditorInfo.IME_ACTION_NEXT && active === this && editTable("next")
            }
            setOnKeyListener { _, code, event ->
                code == KeyEvent.KEYCODE_TAB && event.action == KeyEvent.ACTION_DOWN &&
                    !event.isShiftPressed && active === this && editTable("next")
            }
            watch {
                if (active === this) {
                    val table = grid.edited(cell, "set", text.toString())
                    tableEnd = start + table.length
                    update(before + table + after)
                }
            }
        }
        active = field
        focus(field)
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
                .setPositiveButton("Remove") { _, _ -> apply() }.show()
        } else apply()
        return true
    }
}
