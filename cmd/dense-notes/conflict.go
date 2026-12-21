package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func (ui *notesWindow) updateConflict() {
	if ui.selected.HasConflict {
		ui.resolve.Show()
	} else {
		ui.resolve.Hide()
	}
}

func versionTime(n notebook.Note) string {
	if n.Updated <= 1 {
		return "Original version"
	}
	return time.UnixMilli(n.Updated).Format("Jan 2, 2006  15:04:05")
}

func versionHeader(n notebook.Note, action fyne.CanvasObject) *fyne.Container {
	info := []string{versionTime(n)}
	if n.Pinned {
		info = append(info, "Pinned")
	}
	if n.Archived {
		info = append(info, "Archived")
	}
	if n.Trashed {
		info = append(info, "In Trash")
	}
	title := widget.NewLabelWithStyle(n.Name(), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Wrapping, title.Selectable = fyne.TextWrapWord, true
	title.SizeName = theme.SizeNameSubHeadingText
	content := container.NewVBox(container.NewBorder(nil, nil, nil, action, title), hint(strings.Join(info, "   ·   ")))
	if len(n.Tags) != 0 {
		content.Add(hint("#" + strings.Join(n.Tags, "  #")))
	}
	content.Add(widget.NewSeparator())
	return content
}

func versionSource(n notebook.Note) *widget.Label {
	body := widget.NewLabel(n.Text)
	body.Wrapping, body.Selectable = fyne.TextWrapWord, true
	if n.Text == "" {
		body.Importance = widget.LowImportance
		body.SetText("(Empty)")
	}
	return body
}

func (ui *notesWindow) resolveConflict() {
	if !ui.retrySave() {
		return
	}
	snapshot := ui.book.Conflicts(ui.selected.ID)
	if len(snapshot) < 2 {
		ui.refresh(false)
		dialog.ShowInformation("Conflict resolved", "There are no other versions to compare.", ui.w)
		return
	}
	// Keep the editor's version in the first column without changing the
	// ordered snapshots Resolve compares against the current notebook.
	versions := slices.Clone(snapshot)
	current := slices.IndexFunc(versions, func(n notebook.Note) bool { return n.ID == ui.selected.ID })
	versions[0], versions[current] = versions[current], versions[0]
	size := ui.w.Canvas().Size()
	width := min(float32(940), size.Width-80)
	columnWidth := (width - theme.Padding()) / 2
	columns := container.NewHBox()
	checks := make([]*widget.Check, len(versions))
	count := widget.NewLabel("")
	count.Importance = widget.LowImportance
	apply := widget.NewButton("Keep selected", nil)
	apply.Importance = widget.HighImportance
	var keep []string
	update := func(bool) {
		keep = nil
		for i, check := range checks {
			if check.Checked {
				keep = append(keep, versions[i].ID)
			}
		}
		count.SetText(fmt.Sprintf("%d of %d selected", len(keep), len(versions)))
		if len(keep) == len(versions) {
			apply.SetText("Keep all")
		} else {
			apply.SetText("Keep selected")
		}
		if len(keep) == 0 {
			apply.Disable()
		} else {
			apply.Enable()
		}
	}
	for i, n := range versions {
		label := fmt.Sprintf("Version %d", i+1)
		if i == 0 {
			label += "  (current)"
		}
		checks[i] = widget.NewCheck(label, update)
		// Keep the choice visible as the user scrolls through the full Markdown.
		content := versionHeader(n, nil)
		content.Add(versionSource(n))
		preview := container.NewBorder(checks[i], nil, nil, nil, container.NewVScroll(content))
		columns.Add(minimum(columnWidth, 0, inset(0, 0, 6, 8, preview)))
	}
	checks[0].SetChecked(true)
	view := container.NewHScroll(columns)
	view.SetMinSize(fyne.NewSize(width, min(420, size.Height-190)))
	toolbar := buttonRow(widget.NewLabel("Select one or more versions to keep. The others move to Trash."))
	if len(versions) > 2 {
		move := func(direction float32) {
			offset := view.Offset.X + direction*(columnWidth+theme.Padding())
			offset = min(max(0, offset), columns.MinSize().Width-width)
			view.ScrollToOffset(fyne.NewPos(offset, 0))
		}
		toolbar.Add(layout.NewSpacer())
		toolbar.Add(widget.NewButton("Previous", func() { move(-1) }))
		toolbar.Add(widget.NewButton("Next", func() { move(1) }))
	}
	d := newPanel(ui.w, "Resolve conflict", container.NewVBox(toolbar, widget.NewSeparator(), view))
	apply.OnTapped = func() {
		d.Hide()
		// Resolve checks these exact snapshots so an intervening sync cannot
		// send a newer edit to Trash without showing it to the user first.
		if err := ui.book.Resolve(snapshot, keep); err != nil {
			ui.refresh(false)
			dialog.ShowError(err, ui.w)
			return
		}
		ui.showResolved(keep[0])
	}
	d.actions(count, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), apply)
	d.Show()
}

// Follow the chosen version even if its tags or title no longer match the
// active filter, or the choice restored the note from Trash.
func (ui *notesWindow) showResolved(id string) {
	ui.refresh(false)
	selected := func(n notebook.Note) bool { return n.ID == id }
	idx := slices.IndexFunc(ui.notes, selected)
	if idx < 0 {
		view := "All notes"
		if slices.ContainsFunc(ui.book.List("Archived", ""), selected) {
			view = "Archived"
		}
		ui.changeView(view)
		idx = slices.IndexFunc(ui.notes, selected)
	}
	if idx >= 0 {
		ui.showNote(ui.notes[idx])
		ui.updateList(idx, false)
		ui.focusBody()
	}
}
