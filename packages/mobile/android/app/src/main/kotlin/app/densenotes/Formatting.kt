package app.densenotes

import android.content.Context
import android.view.View
import android.widget.HorizontalScrollView
import android.widget.PopupMenu
import android.widget.TextView
import mobile.Mobile
import org.json.JSONObject

internal data class Cell(val row: Int, val col: Int, val caret: Int = 0)

// Offsets refer to the table block, in UTF-16 units as used by EditText.
internal class Grid(val source: String, data: JSONObject) {
    val cells = data.getJSONArray("Cells")
    val rows = cells.length()
    val columns = cells.getJSONArray(0).length()
    private val starts = data.getJSONArray("Starts")

    fun value(cell: Cell) = cells.getJSONArray(cell.row).getString(cell.col)
    fun start(row: Int, col: Int) = starts.getJSONArray(row).getInt(col)

    // Grid values contain literal pipes. Markdown has an extra backslash for each.
    fun cellAt(row: Int, col: Int, offset: Int): Cell {
        val cell = Cell(row, col)
        val text = value(cell)
        var pos = start(row, col)
        for (i in text.indices) {
            if (pos >= offset) return cell.copy(caret = i)
            pos += if (text[i] == '|') 2 else 1
        }
        return cell.copy(caret = text.length)
    }

    fun at(offset: Int): Cell {
        var cell = Cell(0, 0)
        for (row in 0 until rows) for (col in 0 until columns) {
            val start = start(row, col)
            if (start > offset) return cellAt(cell.row, cell.col, offset)
            cell = Cell(row, col)
        }
        return cellAt(cell.row, cell.col, offset)
    }

    fun edited(cell: Cell, action: String, value: String = ""): String =
        Mobile.tableEdit(source, action, cell.row.toLong(), cell.col.toLong(), value)

    fun populated(cell: Cell, row: Boolean) = if (row) {
        (0 until columns).any { value(Cell(cell.row, it)).isNotBlank() }
    } else {
        (0 until rows).any { value(Cell(it, cell.col)).isNotBlank() }
    }

    companion object {
        fun read(source: String): Grid? {
            val data = Mobile.readTable(source)
            return if (data == "null") null else Grid(source, JSONObject(data))
        }
    }
}

// Cell actions may scroll on narrow screens. The editor keeps undo and redo fixed.
internal class Formatting(private val context: Context, private val apply: (String) -> Unit) {
    private val row = context.actionRow()
    private var list: String? = null
    val view = HorizontalScrollView(context).apply {
        isHorizontalScrollBarEnabled = false
        addView(row)
    }

    private fun tool(label: String, description: String, action: String? = null): TextView {
        val button = context.button(label) { action?.let(apply) }
        button.contentDescription = description
        button.tooltipText = description
        button.pad(6, 0)
        button.textSize = 14f
        row.addView(button)
        return button
    }

    fun tasks(anchor: View) = ActionMenu(anchor).apply {
        action("Check all", R.drawable.ic_check_all) { apply("checkAll") }
        action("Uncheck all", R.drawable.ic_uncheck_all) { apply("uncheckAll") }
        action("Clear checked", R.drawable.ic_trash) { apply("clearChecked") }
    }

    fun normal(kind: String = "") {
        if (list == kind) return
        list = kind
        row.removeAllViews()
        view.scrollTo(0, 0)
        if (kind.isNotEmpty()) {
            row.addView(context.icon(R.drawable.ic_indent_decrease, "Decrease indent") { apply("outdent") })
            row.addView(context.icon(R.drawable.ic_indent_increase, "Increase indent") { apply("indent") })
            if (kind == "checklist") tool("Tasks", "Tasks").apply {
                symbol(R.drawable.ic_chevron_down, blue, 16, trailing = true)
                setOnClickListener { tasks(it).show() }
            }
            row.addView(context.icon(R.drawable.ic_list_check, "Checklist") { apply("checklist") })
            row.addView(context.icon(R.drawable.ic_table, "Insert table") { apply("table") })
            return
        }
        tool("Checklist", "Checklist", "checklist").apply {
            symbol(R.drawable.ic_list_check, neutral)
            setTextColor(ink)
        }
        tool("Table", "Insert table", "table").apply {
            symbol(R.drawable.ic_table, neutral)
            setTextColor(ink)
        }
    }

    fun table(cell: Cell, columns: Int) {
        list = null
        row.removeAllViews()
        view.scrollTo(0, 0)
        tool("+ Row", "Insert row below", "addRow")
        tool("+ Column", "Insert column to the right", "addColumn")
        val remove = tool("Remove", "Remove row or column")
        remove.isEnabled = cell.row > 0 || columns > 1
        if (!remove.isEnabled) remove.setTextColor(neutral)
        remove.setOnClickListener {
            val menu = PopupMenu(context, remove)
            if (cell.row > 0) menu.menu.add("Remove row").setOnMenuItemClickListener { apply("removeRow"); true }
            if (columns > 1) menu.menu.add("Remove column").setOnMenuItemClickListener { apply("removeColumn"); true }
            menu.show()
        }
        tool("Done", "Finish editing table", "done")
    }
}
