package main

import (
	"strings"
	"time"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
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
	preview := container.NewStack()
	list := widget.NewList(func() int { return len(versions) }, func() fyne.CanvasObject {
		return container.NewVBox(singleLine(""), lineCaption(""))
	}, func(i int, obj fyne.CanvasObject) {
		n := versions[i]
		row := obj.(*fyne.Container)
		when := time.UnixMilli(n.Updated).Format("Jan 2, 2006  15:04:05")
		if i == 0 {
			when = "Current version"
		}
		row.Objects[0].(*lineLabel).SetText(when)
		row.Objects[1].(*lineLabel).SetText(n.Name())
	})
	body := container.NewBorder(nil, nil, minimum(186, 0, list), nil, inset(0, 0, buttonGap, 0, preview))
	p := newPanel(ui.w, "Version history", body)
	selected := 0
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
		preview.Objects = []fyne.CanvasObject{versionPreview(versions[i])}
		preview.Refresh()
		if i == 0 {
			restore.Disable()
		} else {
			restore.Enable()
		}
	}
	list.Select(1)
	note := caption("Restoring creates a new version.")
	note.Truncation = fyne.TextTruncateOff
	p.actions(note, layout.NewSpacer(), widget.NewButton("Cancel", p.Hide), restore)
	size := ui.w.Canvas().Size()
	p.Resize(fyne.NewSize(min(860, size.Width-64), min(600, size.Height-64)))
	p.Show()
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
