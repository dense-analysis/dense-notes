package app.densenotes

import android.content.Context
import android.graphics.Typeface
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

    fun at(offset: Int): Cell {
        var cell = Cell(0, 0)
        for (row in 0 until rows) for (col in 0 until columns) {
            val start = start(row, col)
            if (start > offset) return cell
            cell = Cell(row, col, offset - start)
        }
        return cell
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

// Keep the primary actions reachable above the keyboard even on small screens.
internal class Formatting(private val context: Context, private val apply: (String) -> Unit) {
    private val row = context.row()
    val view = HorizontalScrollView(context).apply {
        isHorizontalScrollBarEnabled = false
        addView(row)
    }

    private fun tool(label: String, description: String, action: String): TextView {
        val button = context.button(label) { apply(action) }
        button.contentDescription = description
        button.tooltipText = description
        button.minWidth = context.dp(48)
        button.pad(8, 0)
        row.addView(button)
        return button
    }

    fun normal() {
        row.removeAllViews()
        view.scrollTo(0, 0)
        tool("Checklist", "Checklist", "checklist")
        tool("Table", "Insert table", "table")
        row.addView(context.icon(R.drawable.ic_image, "Insert image") { apply("image") })
        tool("B", "Bold", "bold")
        tool("I", "Italic", "italic").typeface = Typeface.defaultFromStyle(Typeface.ITALIC)
        val more = context.icon(R.drawable.ic_more, "More formatting") {}
        more.setOnClickListener {
            val menu = PopupMenu(context, more)
            for ((label, action) in listOf("Heading" to "heading", "Bullet list" to "bullet",
                "Strikethrough" to "strike", "Inline code" to "code", "Mermaid diagram" to "mermaid")) {
                menu.menu.add(label).setOnMenuItemClickListener { apply(action); true }
            }
            menu.show()
        }
        row.addView(more)
    }

    fun table(cell: Cell, columns: Int) {
        row.removeAllViews()
        view.scrollTo(0, 0)
        tool("+ Row", "Insert row below", "addRow")
        tool("+ Column", "Insert column to the right", "addColumn")
        val remove = tool("Remove", "Remove row or column", "remove")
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
