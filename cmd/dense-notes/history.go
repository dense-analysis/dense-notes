package main

import (
	"strings"

	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func (ui *notesWindow) versionHistory() {
	if !ui.retrySave() || ui.selected.ID == "" {
		return
	}
	current := ui.selected
	busy := dialog.NewCustomWithoutButtons("Version history", widget.NewLabel("Loading previous versions…"), ui.w)
	busy.Show()
	ui.doc.background(func() {
		previous, err := ui.book.Versions(current.ID)
		fyne.Do(func() {
			busy.Hide()
			switch {
			case err != nil:
				dialog.ShowError(err, ui.w)
			case len(previous) == 0:
				dialog.ShowInformation("Version history", "No earlier versions saved yet.", ui.w)
			default:
				ui.showVersions(current, previous)
			}
		})
	})
}

func (ui *notesWindow) showVersions(current notebook.Note, previous []notebook.Note) {
	versions := append([]notebook.Note{current}, previous...)
	preview := blockView{ui: ui, column: container.NewVBox(), background: ui.doc.background}
	preview.scroll = container.NewVScroll(inset(0, buttonMargin, buttonGap, buttonGap, preview.column))
	selected := 1
	source := false
	mode := button("Markdown", "code", nil)
	mode.OnTapped = func() {
		source = !source
		setSourceButton(mode, source)
		preview.showVersion(versions[selected], mode, source)
	}
	var list *widget.List
	selectVersion := func(index int) {
		ui.w.Canvas().Focus(list)
		list.Select(index)
	}
	list = widget.NewList(func() int { return len(versions) }, newRow, func(i int, obj fyne.CanvasObject) {
		row := obj.(*noteRow)
		row.index, row.selectVersion = i, selectVersion
		row.update(versions[i], i == selected)
	})
	list.HideSeparators = true
	split := paneSplit(minimum(228, 0, list), minimum(270, 0, preview.scroll), 280)
	body := container.NewStack(canvas.NewRectangle(colors.paper), split)
	p := newPanel(ui.w, "Version history", body)
	// A decode already in flight should stop here, even on rapid navigation.
	p.closed = func() { preview.column.Objects = nil }
	restore := widget.NewButton("Restore version", func() {
		p.Hide()
		if ui.selected.ID != current.ID || ui.selected.Revision != current.Revision ||
			ui.saveErr != nil || ui.draftingTag {
			dialog.ShowInformation("Note changed", "Reopen version history to restore a version.", ui.w)
			return
		}
		// The book verifies both snapshots against the latest state before
		// saving. Never overwrite an edit that arrived during the preview.
		n, err := ui.book.RestoreVersion(current, versions[selected].Revision)
		if err != nil {
			ui.refresh(false)
			dialog.ShowError(err, ui.w)
			return
		}
		ui.applyVersion(n)
	})
	restore.Importance = widget.HighImportance
	list.OnSelected = func(i int) {
		selected = i
		list.Refresh()
		preview.showVersion(versions[i], mode, source)
		if i == 0 {
			restore.Disable()
		} else {
			restore.Enable()
		}
	}
	list.Select(selected)
	note := caption("Restoring creates a new version.")
	note.Truncation = fyne.TextTruncateOff
	p.actions(note, layout.NewSpacer(), widget.NewButton("Cancel", p.Hide), restore)
	size := ui.w.Canvas().Size()
	p.Resize(fyne.NewSize(min(1024, size.Width-48), min(720, size.Height-48)))
	p.Show()
}

func (v *blockView) showVersion(n notebook.Note, mode *widget.Button, source bool) {
	rows := []fyne.CanvasObject{versionHeader(n, mode)}
	if source || n.Text == "" {
		rows = append(rows, versionSource(n))
	} else {
		text := strings.ReplaceAll(n.Text, "\r\n", "\n")
		last := -1
		for _, block := range markdown.Parse(text) {
			if space := v.blankLines(text, last, block.Start); space != nil {
				rows = append(rows, space)
			}
			rows = append(rows, v.renderBlock(block))
			last = block.End
		}
	}
	v.column.Objects = rows
	v.scroll.Refresh()
	v.scroll.ScrollToTop()
	v.loadNextPreview()
}

// Restore has already saved through the notebook. Treat text and metadata
// as one undoable change and retain earlier steps for this same note.
func (ui *notesWindow) applyVersion(n notebook.Note) {
	d := ui.doc
	c := difference(ui.selected.Text, strings.ReplaceAll(n.Text, "\r\n", "\n"))
	c.rendered = true
	if !d.fields.matches(n) {
		c.fields = &fieldEdit{old: d.fields, next: fieldsOf(n)}
	}
	if c.old != c.next || c.fields != nil {
		d.pushUndo(c)
		d.redoStack = nil
	}
	ui.loadNote(n)
	ui.focusBody()
	ui.refreshAfterEdit()
}
