package main

import (
	"time"
	"unicode/utf8"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func (d *document) toolbar() fyne.CanvasObject {
	action := func(name string) func() { return func() { d.format(name) } }
	table := widget.NewButtonWithIcon("Table", theme.GridIcon(), action("table"))
	table.Importance = widget.LowImportance
	bold := widget.NewButton("Bold", action("bold"))
	italic := widget.NewButton("Italic", action("italic"))
	bold.Importance, italic.Importance = widget.LowImportance, widget.LowImportance
	more := button("More", "arrow-down", nil)
	more.OnTapped = func() {
		d.ui.popup(fyne.NewMenu("Format",
			fyne.NewMenuItem("Heading", action("heading")),
			fyne.NewMenuItem("Bulleted list", action("bullet")),
			fyne.NewMenuItem("Strikethrough", action("strike")),
			fyne.NewMenuItem("Inline code", action("code")),
		), more)
	}
	d.formatBar = container.NewHBox(button("Checklist", "list-check", action("checklist")),
		table, widget.NewSeparator(), bold, italic, more)
	d.cellBar = d.tableToolbar()
	d.cellBar.Hide()
	return container.NewStack(d.formatBar, d.cellBar)
}

// Collapse to the left edge regardless of which way the selection was made.
func (e *input) selection() (int, int) {
	length := len(e.SelectedText())
	if length != 0 {
		e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
	}
	start := e.byteOffset()
	return start, start + length
}

func (e *input) selectBytes(start, end int) {
	e.setCursor(start)
	if end <= start || start < 0 || end > len(e.Text) {
		return
	}
	// Establish the anchor, then extend once at the last character.
	shift := &fyne.KeyEvent{Name: desktop.KeyShiftLeft}
	e.Entry.KeyDown(shift)
	_, size := utf8.DecodeLastRuneInString(e.Text[:end])
	e.setCursor(end - size)
	e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	e.Entry.KeyUp(shift)
}

func (d *document) format(action string) bool {
	if d.ui.selected.ID == "" {
		return false
	}
	e := d.ui.body
	start, end := e.selection()
	text := d.ui.selected.Text
	if d.cell != nil {
		if action != "bold" && action != "italic" {
			return false
		}
		edit := markdown.Format(e.Text, start, end, action)
		d.lastEdit = time.Time{}
		e.SetText(edit.Text)
		e.selectBytes(edit.Start, edit.End)
	} else {
		text += d.gap
		from := d.from + len(d.gap)
		edit := markdown.Format(text, from+start, from+end, action)
		if edit.Text == text {
			e.selectBytes(start, end)
			return false
		}
		d.lastEdit = time.Time{}
		d.record(edit.Text, false)
		d.place(edit.End, false)
		if edit.Start < edit.End && d.from <= edit.Start && d.cell == nil {
			e.selectBytes(edit.Start-d.from, edit.End-d.from)
		}
	}
	d.lastEdit = time.Time{}
	d.ui.focusBody()
	d.reveal()
	return true
}
