package main

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"dense.notes/packages/icons"
	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func sortNotes(notes []notebook.Note, by string) {
	if by == "Modified" {
		return
	}
	slices.SortStableFunc(notes, func(a, b notebook.Note) int {
		if a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		if by == "Created" {
			return cmp.Compare(b.Created, a.Created)
		}
		return cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
	})
}

func (ui *notesWindow) noteList() *fyne.Container {
	ui.search = ui.input()
	ui.search.Icon = icon("search")
	ui.search.SetPlaceHolder("Search notes")
	ui.search.ActionItem = button("", "close", func() { ui.search.SetText("") })
	ui.search.ActionItem.Hide()
	ui.search.OnChanged = func(s string) {
		if s != "" {
			ui.search.ActionItem.Show()
		} else {
			ui.search.ActionItem.Hide()
		}
		if !ui.loading && ui.retrySave() {
			ui.refresh(true)
		}
	}
	ui.search.OnSubmitted = func(string) {
		if len(ui.notes) > 0 {
			ui.focusBody()
		}
	}
	ui.group = singleLine("")
	ui.group.TextStyle.Bold = true
	ui.group.SizeName = theme.SizeNameSubHeadingText
	sortButton := button("", "arrows-sort-down", nil)
	sortButton.OnTapped = func() {
		menu := fyne.NewMenu("Sort by")
		for _, sort := range []string{"Modified", "Created", "Title"} {
			item := fyne.NewMenuItem("Sort by "+strings.ToLower(sort), func() {
				ui.sortBy = sort
				if ui.retrySave() {
					ui.refresh(false)
				}
			})
			item.Checked = ui.sortBy == sort
			menu.Items = append(menu.Items, item)
		}
		ui.popup(menu, sortButton)
	}
	add := button("", "add", ui.create)
	add.Importance = widget.HighImportance
	actions := buttonRow(sortButton, add)
	bar := container.NewBorder(nil, nil, nil, trailingAction(actions), ui.group)
	header := inset(buttonMargin, 9, buttonMargin, buttonMargin, container.NewVBox(bar, inset(6, 0, 0, 0, ui.search)))

	ui.list = widget.NewList(func() int { return len(ui.notes) }, newRow, func(i int, o fyne.CanvasObject) {
		n := ui.notes[i]
		row := o.(*noteRow)
		row.index = i
		row.ui = ui
		row.update(n, n.ID == ui.selected.ID)
	})
	ui.list.HideSeparators = true
	ui.list.OnSelected = func(i int) {
		if ui.loading || i >= len(ui.notes) || !ui.retrySave() {
			return
		}
		// The list is normally polled once per second. A fast round trip
		// between notes must reopen the saved revision and its undo stack.
		if ui.version != ui.book.Status().Version {
			id := ui.notes[i].ID
			ui.refresh(false)
			i = slices.IndexFunc(ui.notes, func(n notebook.Note) bool { return n.ID == id })
			if i < 0 {
				return
			}
			ui.updateList(i, false)
		}
		if ui.notes[i].ID != ui.selected.ID {
			ui.showNote(ui.notes[i])
		}
		ui.focusBody()
		ui.list.Refresh()
	}
	ui.noMatches = caption("No notes here")
	ui.noMatches.Alignment = fyne.TextAlignCenter
	ui.count = lineCaption("")
	footer := container.NewVBox(widget.NewSeparator(), inset(3, 3, 9, 9, ui.count))
	return minimum(240, 0, container.NewBorder(header, footer, nil, nil, ui.noMatches, ui.list))
}

func (ui *notesWindow) updateList(idx int, reset bool) {
	ui.group.SetText(ui.view)
	total := len(ui.notes)
	ui.count.SetText(fmt.Sprintf("%d notes", total))
	if total == 1 {
		ui.count.SetText("1 note")
	}
	ui.loading = true
	defer func() { ui.loading = false }()
	if total == 0 {
		ui.list.UnselectAll()
		ui.list.Hide()
		ui.noMatches.Show()
		if ui.search.Text != "" {
			ui.noMatches.SetText("No matches")
		} else {
			ui.noMatches.SetText("No notes here")
		}
		return
	}
	ui.noMatches.Hide()
	ui.list.Show()
	ui.list.Refresh()
	if idx < 0 {
		ui.list.UnselectAll()
	} else {
		ui.list.Select(idx)
	}
	if reset {
		ui.list.ScrollToTop()
	}
}

func (ui *notesWindow) popup(menu *fyne.Menu, button fyne.CanvasObject) {
	widget.ShowPopUpMenuAtRelativePosition(menu, ui.w.Canvas(), fyne.NewPos(0, button.Size().Height), button)
}

type noteRow struct {
	widget.BaseWidget
	index              int
	selectVersion      func(int)
	id, revision       string
	updated            int64
	conflicted         bool
	ui                 *notesWindow
	stripe, background *canvas.Rectangle
	title, meta        *lineLabel
	progress           *canvas.Arc
	ring, tags         *fyne.Container
	symbol             *widget.Icon
}

func (r *noteRow) Tapped(*fyne.PointEvent) {
	if r.selectVersion != nil {
		r.selectVersion(r.index)
		return
	}
	r.ui.w.Canvas().Focus(r.ui.list)
	r.ui.list.Select(r.index)
	if r.ui.saveErr == nil {
		r.ui.focusBody()
	}
}

func (r *noteRow) TappedSecondary(event *fyne.PointEvent) {
	if r.selectVersion != nil || !r.ui.retrySave() {
		return
	}
	r.Tapped(event)
	widget.ShowPopUpMenuAtPosition(r.ui.actions(), r.ui.w.Canvas(), event.AbsolutePosition)
}

func newRow() fyne.CanvasObject {
	row := &noteRow{
		stripe: canvas.NewRectangle(color.Transparent), background: canvas.NewRectangle(color.Transparent),
		title: singleLine(""), meta: lineCaption(""), symbol: widget.NewIcon(nil),
		progress: canvas.NewArc(0, 0, .72, colors.accent),
	}
	row.stripe.SetMinSize(fyne.NewSize(3, 0))
	row.title.TextStyle.Bold = true
	track := canvas.NewArc(0, 360, .72, colors.divider)
	track.SetMinSize(fyne.NewSquareSize(16))
	row.ring = container.NewCenter(container.NewStack(track, row.progress))
	row.tags = container.New(listTags{})
	row.ExtendBaseWidget(row)
	return row
}

func (r *noteRow) CreateRenderer() fyne.WidgetRenderer {
	// Keep both lines at a stable height. The list recycles this renderer
	// between notes with and without checklists and tags.
	title := container.NewBorder(nil, nil, nil, r.ring, r.title)
	details := container.NewBorder(nil, nil, r.meta, nil, r.tags)
	text := container.New(layout.NewCustomPaddedVBoxLayout(0), title, details)
	body := container.NewBorder(nil, widget.NewSeparator(), nil, nil, inset(1, 1, 0, 12, text))
	symbol := inset(6, 0, 8, 1, container.NewVBox(r.symbol))
	row := container.NewBorder(nil, nil, container.NewHBox(r.stripe, symbol), nil, body)
	return widget.NewSimpleRenderer(container.NewStack(r.background, row))
}

// Rounded tag labels follow Standard Notes' list. Limit work for a note
// with many tags and never allow them to displace the timestamp.
type listTags struct{ count int }

func (listTags) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, 20)
}

func (l listTags) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) == 0 {
		return
	}
	x := float32(0)
	shown := 0
	more := objects[len(objects)-1].(*canvas.Text)
	for i, tag := range objects[:len(objects)-1] {
		available := size.Width - x
		if i+1 < l.count {
			remaining := fmt.Sprintf("+%d", l.count-i-1)
			available -= 6 + fyne.MeasureText(remaining, more.TextSize, more.TextStyle).Width
		}
		width := min(tag.MinSize().Width, available)
		if shown != i || width < 38 || i > 0 && width < tag.MinSize().Width {
			tag.Hide()
			continue
		}
		height := tag.MinSize().Height
		tag.Resize(fyne.NewSize(width, height))
		tag.Move(fyne.NewPos(x, (size.Height-height)/2))
		tag.Show()
		shown++
		x += width + 6
	}
	if shown == l.count {
		more.Hide()
		return
	}
	label := fmt.Sprintf("+%d", l.count-shown)
	if more.Text != label {
		more.Text = label
		more.Refresh()
	}
	if x+more.MinSize().Width > size.Width {
		more.Hide()
		return
	}
	more.Move(fyne.NewPos(x, (size.Height-more.MinSize().Height)/2))
	more.Resize(more.MinSize())
	more.Show()
}

func (r *noteRow) setTags(names []string) {
	r.tags.Layout = listTags{len(names)}
	r.tags.Objects = nil
	if len(names) > 0 {
		for _, name := range names[:min(5, len(names))] {
			bg := canvas.NewRectangle(blend(colors.paper, colors.ink, 10))
			bg.CornerRadius = 5
			// Use one text run for a shared baseline. Center the pill behind
			// the label without squeezing its built-in vertical padding.
			label := singleLine("# " + name)
			label.SizeName = theme.SizeNameCaptionText
			width := fyne.MeasureText(label.Text, theme.CaptionTextSize(), label.TextStyle).Width + 16
			pad := max(0, (label.MinSize().Height-20)/2)
			chip := container.NewStack(inset(pad, pad, 0, 0, bg), minimum(max(38, width), 20, inset(0, 0, 2, 2, label)))
			r.tags.Objects = append(r.tags.Objects, chip)
		}
		more := canvas.NewText("", colors.neutral)
		more.TextSize = 12
		r.tags.Objects = append(r.tags.Objects, more)
	}
	r.tags.Refresh()
}

func (r *noteRow) update(n notebook.Note, active bool) {
	if active {
		r.background.FillColor = colors.subtle
		r.stripe.FillColor = colors.accent
	} else {
		r.background.FillColor = color.Transparent
		r.stripe.FillColor = color.Transparent
	}
	r.stripe.Refresh()
	r.background.Refresh()
	if r.id == n.ID && r.updated == n.Updated && r.revision == n.Revision && r.conflicted == n.HasConflict {
		return
	}
	r.id, r.updated, r.revision, r.conflicted = n.ID, n.Updated, n.Revision, n.HasConflict
	name := "notes"
	if n.HasConflict {
		name = "warning"
	} else if n.Pinned {
		name = "pin-filled"
	}
	r.symbol.SetResource(theme.NewPrimaryThemedResource(icons.Resource(name)))
	r.title.SetText(n.Name())
	progress := markdown.ChecklistProgress(n.Text)
	if progress < 0 {
		r.ring.Hide()
	} else {
		r.progress.EndAngle = 360 * float32(progress)
		r.progress.Refresh()
		r.ring.Show()
	}
	date := time.UnixMilli(n.Updated).Format("Jan 2, 2006  15:04")
	if n.Updated <= 1 {
		date = "Getting started"
	}
	if r.selectVersion != nil {
		date = versionTime(n)
		if r.index == 0 {
			date = "Current version"
		}
	} else if n.HasConflict {
		date = "Conflict   ·   " + date
	}
	r.meta.Truncation = fyne.TextTruncateOff
	r.meta.SetText(date)
	r.setTags(n.Tags)
	r.Refresh()
}
