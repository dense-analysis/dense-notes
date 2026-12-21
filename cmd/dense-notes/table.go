package main

import (
	"strings"
	"time"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// While a cell is active, the document's editable span is the whole table.
// The native field contains just that cell, so typing, selection and paste
// cannot overwrite a separator or another cell.
type tableCell struct {
	table           *markdown.Table
	row, col, caret int
	scroll          *container.Scroll
}

func activeCell(text string, b markdown.Block, pos int, target *tableCell) *tableCell {
	t := markdown.ReadTable(text[b.Start:b.End])
	if t == nil || len(t.Cells) != len(b.Rows) || len(t.Align) != len(b.Align) {
		return nil
	}
	if target == nil {
		row, col := t.CellAt(pos - b.Start)
		start := b.Start + t.CellOffset(row, col)
		caret := max(pos-start, 0)
		if pos > start {
			caret -= strings.Count(text[start:pos], "\\|")
		}
		target = &tableCell{row: row, col: col, caret: caret}
	}
	if target.row >= len(t.Cells) || target.col >= len(t.Align) {
		return nil
	}
	target.table = t
	return target
}

func (c *tableCell) reveal(active fyne.CanvasObject) {
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	x := position(active).X - position(c.scroll).X
	left := c.scroll.Offset.X
	if x < 0 {
		left += x - 4
	} else if right := x + active.Size().Width - c.scroll.Size().Width; right > 0 {
		left += right + 4
	}
	maxLeft := max(float32(0), c.scroll.Content.Size().Width-c.scroll.Size().Width)
	c.scroll.ScrollToOffset(fyne.NewPos(min(max(0, left), maxLeft), 0))
}

func (d *document) tableToolbar() *fyne.Container {
	remove := widget.NewButton("Remove", nil)
	remove.Importance = widget.LowImportance
	remove.OnTapped = func() {
		c := d.cell
		if c == nil {
			return
		}
		row := fyne.NewMenuItem("Remove row", func() { d.editTable("removeRow") })
		row.Disabled = c.row == 0
		col := fyne.NewMenuItem("Remove column", func() { d.editTable("removeColumn") })
		col.Disabled = len(c.table.Align) == 1
		d.ui.popup(fyne.NewMenu("Remove", row, col), remove)
	}
	return buttonRow(
		button("Row", "add", func() { d.editTable("addRow") }),
		button("Column", "add", func() { d.editTable("addColumn") }),
		remove, widget.NewButton("Done", d.leaveTable))
}

func (d *document) leaveTable() {
	text := d.ui.selected.Text
	next := min(d.to+1, len(text))
	d.place(next, next == len(text))
	d.ui.focusBody()
	d.reveal()
}

func (d *document) enterCell(start, row, col, caret int) {
	d.placeAt(start, false, &tableCell{row: row, col: col, caret: caret})
	d.ui.focusBody()
	d.reveal()
}

func (d *document) saveTable() {
	text := d.ui.selected.Text
	table := d.cell.table.Markdown()
	next := text[:d.from] + table + text[d.to:]
	d.to = d.from + len(table)
	d.record(next, false)
}

func (d *document) editTable(action string) {
	c := d.cell
	if c == nil || !c.table.Apply(action, c.row, c.col, "") {
		return
	}
	d.lastEdit = time.Time{}
	d.saveTable()
	d.lastEdit = time.Time{}
	r, col := c.row, c.col
	switch action {
	case "addRow":
		r++
	case "addColumn":
		col++
	}
	d.enterCell(d.from, min(r, len(c.table.Cells)-1), min(col, len(c.table.Align)-1), 0)
}

func (e *input) KeyDown(key *fyne.KeyEvent) {
	if key.Name == desktop.KeyShiftLeft || key.Name == desktop.KeyShiftRight {
		if e.SelectedText() == "" {
			e.anchor = e.byteOffset()
		}
		e.shift = true
	}
	e.Entry.KeyDown(key)
}

func (e *input) KeyUp(key *fyne.KeyEvent) {
	if key.Name == desktop.KeyShiftLeft || key.Name == desktop.KeyShiftRight {
		e.shift = false
	}
	e.Entry.KeyUp(key)
}

func (d *document) cellKey(key fyne.KeyName, reverse bool) bool {
	c := d.cell
	row, col := c.row, c.col
	width := len(c.table.Align)
	step := 1
	if reverse {
		step = -1
	}
	switch key {
	case fyne.KeyEscape:
		d.leaveTable()
		return true
	case fyne.KeyTab:
		next := max(0, row*width+col+step)
		row, col = next/width, next%width
	case fyne.KeyReturn, fyne.KeyEnter:
		row = max(0, row+step)
	default:
		return false
	}
	if row == len(c.table.Cells) {
		d.editTable("addRow")
		if col == c.col {
			return true
		}
	}
	d.enterCell(d.from, row, col, 0)
	return true
}
