package main

import (
	"strings"
	"time"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Until space is typed, hashes are ordinary editable title text.
func (d *document) retypeHeading(edit markdown.Edit) bool {
	start, text := d.marker.Start, d.ui.selected.Text
	prefix := text[start:d.from]
	if strings.HasSuffix(prefix, "#") { // An empty ATX heading can omit its separator.
		prefix += " "
	}
	line := markdown.RetypeHeading(prefix+edit.Text, len(prefix)+edit.End)
	if line.End == 0 {
		return false
	}
	// Coalesce the typed hashes and the prefix change into one undo step.
	end := d.from + edit.End - 1
	for n := len(d.undoStack); n > 0 && end > d.from; n-- {
		last := d.undoStack[n-1]
		if last.rendered || last.fields != nil || last.old != "" || last.at < d.from ||
			last.at+len(last.next) != end || strings.Trim(last.next, "#") != "" {
			break
		}
		d.undoStack = d.undoStack[:n-1]
		end = last.at
	}
	if old, next := text[start:end], line.Text[:line.End]; old != next {
		d.pushUndo(change{at: start, old: strings.Clone(old), next: strings.Clone(next)})
	}
	d.lastEdit = time.Time{}
	d.redoStack = nil
	d.store(text[:start] + line.Text + text[d.to:])
	d.place(start+line.End, false)
	return true
}

func (d *document) toolbar() fyne.CanvasObject {
	action := func(name string) func() { return func() { d.format(name) } }
	table := widget.NewButtonWithIcon("Table", theme.GridIcon(), action("table"))
	table.Importance = widget.LowImportance
	d.formatBar = buttonRow(button("Checklist", "list-check", action("checklist")), table)
	// Keep the insertion actions available as icons in a narrow list row.
	d.tasks = button("Tasks", "chevron-down", func() {
		d.ui.popup(fyne.NewMenu("Tasks",
			menuItem("Check all", "check-all", action("checkAll")),
			menuItem("Uncheck all", "uncheck-all", action("uncheckAll")),
			menuItem("Clear checked", "trash", action("clearChecked")),
		), d.tasks)
	})
	d.tasks.IconPlacement = widget.ButtonIconTrailingText
	d.listBar = buttonRow(
		newNamedButton("Decrease indent", icon("indent-decrease"), action("outdent")),
		newNamedButton("Increase indent", icon("indent-increase"), action("indent")),
		d.tasks,
		newNamedButton("Checklist", icon("list-check"), action("checklist")),
		newNamedButton("Table", theme.GridIcon(), action("table")),
	)
	d.listBar.Hide()
	d.cellBar = d.tableToolbar()
	d.cellBar.Hide()
	return container.NewStack(d.formatBar, d.listBar, d.cellBar)
}

func (d *document) showTools() {
	bar := d.formatBar
	task := false
	switch {
	case d.cell != nil:
		bar = d.cellBar
	case d.marker != nil && (d.marker.Kind == "task" || d.marker.Kind == "item"):
		bar = d.listBar
		task = d.marker.Kind == "task"
	}
	if task != d.tasks.Visible() {
		if task {
			d.tasks.Show()
		} else {
			d.tasks.Hide()
		}
		// Move the following insertion buttons when the middle action changes.
		d.listBar.Refresh()
	}
	for _, row := range []*fyne.Container{d.formatBar, d.listBar, d.cellBar} {
		if row == bar {
			row.Show()
		} else {
			row.Hide()
		}
	}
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

func (d *document) format(action string) bool {
	if d.ui.selected.ID == "" {
		return false
	}
	e := d.ui.body
	// List commands operate on the original Markdown offsets. Expanding
	// a cross-block selection first would discard the focused list item.
	setChecks := action == "checkAll" || action == "uncheckAll"
	checklist := setChecks || action == "clearChecked"
	if action != "indent" && action != "outdent" && !checklist {
		d.editRange()
	}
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
		a, b := from+start, from+end
		// Task actions target the active checklist, even if a backwards
		// drag also selected text in an earlier list.
		if d.span != nil && !checklist {
			a, b = d.span.bounds()
		}
		if d.source && action == "enter" {
			action = "sourceEnter"
		}
		edit := markdown.Format(text, a, b, action)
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
			d.ui.focusBody()
			return false
		}
		d.lastEdit = time.Time{}
		d.record(edit.Text, false)
		anchor, caret := edit.Start, edit.End
		if d.span != nil && d.span.anchor > d.span.caret {
			anchor, caret = caret, anchor
		}
		// Checking boxes preserves all offsets. Keep the focused task
		// mounted even if the other end of the selection is in another list.
		focus := caret
		if setChecks && d.span != nil {
			anchor, caret = d.span.anchor, d.span.caret
		}
		d.place(focus, false)
		if anchor != caret && d.cell == nil {
			d.selectRange(anchor, caret)
		}
	}
	d.lastEdit = time.Time{}
	d.ui.focusBody()
	d.reveal()
	return true
}
