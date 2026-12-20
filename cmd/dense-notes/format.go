package main

import (
	"strings"
	"time"
	"unicode/utf8"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type headingSequence struct {
	level    int
	original string
}

// At the beginning of a formatted heading the existing # prefix is
// hidden. Replace it as the user types and consume one optional space.
func (d *document) retypeHeading(r rune) bool {
	seq := d.heading
	d.heading = nil
	if r != '#' && r != ' ' || d.marker == nil || d.marker.Kind != "heading" {
		return false
	}
	e := d.ui.body
	if e.CursorTextOffset() != 0 || e.SelectedText() != "" || e.Disabled() {
		return false
	}
	if r == ' ' {
		return seq != nil
	}
	start, text := d.marker.Start, d.ui.selected.Text
	old := text[start:d.from]
	if seq == nil {
		seq = &headingSequence{original: strings.Clone(old)}
	}
	seq.level = min(6, seq.level+1)
	edit := markdown.RetypeHeading(text[start:d.to], seq.level)
	if edit.End == 0 {
		return false
	}
	if prefix := edit.Text[:edit.End]; prefix != old {
		// A run of hashes is one undo step. Returning to the original
		// level leaves no redundant step at all.
		if old != seq.original {
			d.undoStack = d.undoStack[:len(d.undoStack)-1]
		}
		if prefix != seq.original {
			d.pushUndo(change{at: start, old: seq.original, next: strings.Clone(prefix)})
		}
		d.lastEdit = time.Time{}
		d.redoStack = nil
		d.store(text[:start] + edit.Text + text[d.to:])
		d.place(start+edit.End, false)
	}
	d.heading = seq
	return true
}

func (d *document) toolbar() fyne.CanvasObject {
	action := func(name string) func() { return func() { d.format(name) } }
	table := widget.NewButtonWithIcon("Table", theme.GridIcon(), action("table"))
	table.Importance = widget.LowImportance
	d.formatBar = container.NewHBox(button("Checklist", "list-check", action("checklist")), table)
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
	e.anchor = start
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
	if d.inline != nil && (action == "bold" || action == "italic" || action == "strike" || action == "code") {
		edit := d.inline.Format(start, end, action)
		d.lastEdit = time.Time{}
		d.saveEntry(edit.Text)
		d.applyInline(edit)
	} else {
		if d.cell != nil {
			return false
		}
		if d.inline != nil {
			start, end = d.inline.SourceOffset(start), d.inline.SourceOffset(end)
		}
		text += d.gap
		from := d.from + len(d.gap)
		edit := markdown.Format(text, from+start, from+end, action)
		if action == "enter" && edit.Text == text && d.inline != nil {
			// Ordinary paragraphs still need an explicit source caret. A
			// native newline can otherwise land on a hidden delimiter or
			// let the following block take over the blank line.
			to := d.to + len(d.gap)
			part := markdown.InlineBreak(text[from:to], start, end)
			pos := from + part.End
			edit = markdown.Edit{Text: text[:from] + part.Text + text[to:], Start: pos, End: pos}
		} else if edit.Text == text {
			d.selectSource(start, end)
			return false
		}
		d.lastEdit = time.Time{}
		d.record(edit.Text, false)
		d.place(edit.End, false)
		if edit.Start < edit.End && d.from <= edit.Start && d.cell == nil {
			d.selectSource(edit.Start-d.from, edit.End-d.from)
		}
	}
	d.lastEdit = time.Time{}
	d.ui.focusBody()
	d.reveal()
	return true
}
