package main

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Entry's own undo history is cleared when the active block changes. Keep
// compact diffs against the whole Markdown document, including hidden markup.
type editHistory struct {
	undoStack, redoStack []change
}

type savedEdits struct {
	id, revision string
	editHistory
}

type change struct {
	at        int
	old, next string
	rendered  bool
	fields    *fieldEdit
}

// Never replay a revision, conflict link, ID or timestamp. The notebook
// decides those on each save, including when a sync races an undo.
type noteFields struct {
	title                     string
	tags                      []string
	pinned, archived, trashed bool
}

type fieldEdit struct {
	old, next noteFields
}

func fieldsOf(n notebook.Note) noteFields {
	return noteFields{n.Title, slices.Clone(n.Tags), n.Pinned, n.Archived, n.Trashed}
}

func (f noteFields) matches(n notebook.Note) bool {
	return f.title == n.Title && f.pinned == n.Pinned && f.archived == n.Archived &&
		f.trashed == n.Trashed && slices.Equal(f.tags, n.Tags)
}

func (d *document) openHistory(old, next notebook.Note) {
	// Only restore offsets against the exact revision that was edited.
	// Visiting a different note or returning from Trash keeps its history,
	// but incoming sync edits replace it. Keep only recently edited notes.
	if old.ID == next.ID && old.Revision == next.Revision {
		return
	}
	if old.ID != next.ID && old.Revision != "" && (len(d.undoStack) > 0 || len(d.redoStack) > 0) {
		d.recent = append(d.recent, savedEdits{old.ID, old.Revision, d.editHistory})
	}
	d.editHistory = editHistory{}
	for i, edits := range d.recent {
		if edits.id == next.ID {
			if edits.revision == next.Revision {
				d.editHistory = edits.editHistory
			}
			d.recent = slices.Delete(d.recent, i, i+1)
			break
		}
	}
	if len(d.recent) > 16 {
		d.recent = slices.Delete(d.recent, 0, 1)
	}
}

// Keep the history icons secondary and leave room for the cell controls
// when the editor pane is at its minimum width.
type historyTheme struct{ fyne.Theme }

func (t historyTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == theme.SizeNameInlineIcon {
		return 18
	}
	return t.Theme.Size(name)
}

func (d *document) historyButtons() fyne.CanvasObject {
	d.ui.undoButton = widget.NewButtonWithIcon("", theme.ContentUndoIcon(), func() { d.undo(false) })
	d.ui.redoButton = widget.NewButtonWithIcon("", theme.ContentRedoIcon(), func() { d.undo(true) })
	d.ui.undoButton.Importance, d.ui.redoButton.Importance = widget.LowImportance, widget.LowImportance
	d.updateHistoryButtons()
	return container.NewThemeOverride(buttonRow(d.ui.undoButton, d.ui.redoButton), historyTheme{fyne.CurrentApp().Settings().Theme()})
}

func (d *document) updateHistoryButtons() {
	set := func(b *widget.Button, enabled bool) {
		if enabled {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	set(d.ui.undoButton, len(d.undoStack) > 0)
	set(d.ui.redoButton, len(d.redoStack) > 0)
}

var redoShortcut = &desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierShortcutDefault | fyne.KeyModifierShift}

func (d *document) historyShortcut(s fyne.Shortcut) bool {
	switch s.(type) {
	case *fyne.ShortcutUndo:
		d.undo(false)
	case *fyne.ShortcutRedo:
		d.undo(true)
	default:
		if s.ShortcutName() != redoShortcut.ShortcutName() {
			return false
		}
		d.undo(true)
	}
	return true
}

func difference(text, next string) change {
	start := 0
	for start < len(text) && start < len(next) && text[start] == next[start] {
		start++
	}
	for start > 0 && start < len(text) && !utf8.RuneStart(text[start]) {
		start--
	}
	a, b := len(text), len(next)
	for a > start && b > start && text[a-1] == next[b-1] {
		a--
		b--
	}
	for a < len(text) && !utf8.RuneStart(text[a]) {
		a++
		b++
	}
	return change{at: start, old: strings.Clone(text[start:a]), next: strings.Clone(next[start:b])}
}

const typingInterval = 750 * time.Millisecond

func (c change) follows(last change) bool {
	return !last.rendered && last.fields == nil && c.old == "" && utf8.RuneCountInString(c.next) == 1 && c.next != "\n" &&
		last.next != "" && last.at+len(last.next) == c.at && !strings.Contains(last.next, "\n")
}

func (d *document) record(next string, rendered bool) {
	text := d.ui.selected.Text
	if next == text {
		return
	}
	c := difference(text, next)
	c.rendered = rendered
	if n := len(d.undoStack); n > 0 && time.Since(d.lastEdit) < typingInterval && c.follows(d.undoStack[n-1]) {
		d.undoStack[n-1].next += c.next
	} else {
		d.pushUndo(c)
	}
	d.lastEdit = time.Now()
	d.redoStack = nil
	d.store(next)
}

// Tag edits can mutate their slice in place. Compare against our own
// previous snapshot and take a fresh one only when metadata changes.
func (d *document) recordFields() {
	n := d.ui.selected
	if d.fields.matches(n) {
		return
	}
	f := &fieldEdit{d.fields, fieldsOf(n)}
	d.fields = f.next
	d.redoStack = nil
	// Only adjacent edits to the title can join the previous typing run.
	n.Title = f.old.title
	continued := time.Since(d.lastEdit) < typingInterval
	if f.old.matches(n) {
		d.lastEdit = time.Now()
	} else {
		d.lastEdit = time.Time{}
		continued = false
	}
	if count := len(d.undoStack); count > 0 && continued {
		last := d.undoStack[count-1].fields
		if last != nil && difference(f.old.title, f.next.title).follows(difference(last.old.title, last.next.title)) {
			last.next = f.next
			return
		}
	}
	d.pushUndo(change{fields: f})
}

func (d *document) pushUndo(c change) {
	if len(d.undoStack) >= 150 {
		d.undoStack = slices.Delete(d.undoStack, 0, 1)
	}
	d.undoStack = append(d.undoStack, c)
}

func (d *document) store(text string) {
	d.ui.selected.Text = text
	d.ui.save()
	d.ui.updateStats()
}

func (d *document) undo(redo bool) {
	ui := d.ui
	if ui.selected.ID == "" {
		return
	}
	ui.commitTags()
	src, dst := &d.undoStack, &d.redoStack
	if redo {
		src, dst = dst, src
	}
	if len(*src) == 0 {
		return
	}
	c := (*src)[len(*src)-1]
	*src = slices.Delete(*src, len(*src)-1, len(*src))
	*dst = append(*dst, c)
	d.lastEdit = time.Time{}
	if redo {
		c.old, c.next = c.next, c.old
	}
	if c.fields != nil {
		f := c.fields.old
		if redo {
			f = c.fields.next
		}
		d.applyFields(f)
	}
	if c.old != c.next {
		text := ui.selected.Text
		d.store(text[:c.at] + c.old + text[c.at+len(c.next):])
		ui.focusBody()
		if c.rendered && !d.source {
			d.place(len(ui.selected.Text), true)
		} else {
			pos := c.at + len(c.old)
			d.place(pos, pos == len(ui.selected.Text) && strings.Contains(c.old, "\n"))
			d.reveal()
		}
	} else {
		ui.save()
	}
	if c.fields != nil {
		ui.refreshAfterEdit()
	}
}

func (d *document) applyFields(f noteFields) {
	ui := d.ui
	d.fields = f
	n := &ui.selected
	if f.title != n.Title {
		edit := difference(n.Title, f.title)
		n.Title = f.title
		ui.loading = true
		ui.title.SetText(f.title)
		ui.loading = false
		ui.w.Canvas().Focus(ui.title)
		ui.title.setCursor(edit.at + len(edit.next))
	}
	n.Tags = slices.Clone(f.tags)
	n.Pinned, n.Archived, n.Trashed = f.pinned, f.archived, f.trashed
	ui.updateTags()
	ui.updatePin()
}
