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
	ui.group = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	ui.group.SizeName = theme.SizeNameSubHeadingText
	ui.group.Truncation = fyne.TextTruncateEllipsis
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
	actions := container.NewHBox(sortButton, add)
	bar := container.NewBorder(nil, nil, nil, actions, ui.group)
	header := inset(11, 9, 12, 12, container.NewVBox(bar, inset(6, 0, 0, 0, ui.search)))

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
		if ui.notes[i].ID != ui.selected.ID {
			ui.showNote(ui.notes[i])
		}
		ui.focusBody()
		ui.list.Refresh()
	}
	ui.noMatches = caption("No notes here")
	ui.noMatches.Alignment = fyne.TextAlignCenter
	ui.count = caption("")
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
	index                int
	id                   string
	updated              int64
	conflicted           bool
	ui                   *notesWindow
	stripe, background   *canvas.Rectangle
	title, snippet, meta *widget.Label
	symbol               *widget.Icon
}

func (r *noteRow) Tapped(*fyne.PointEvent) {
	r.ui.w.Canvas().Focus(r.ui.list)
	r.ui.list.Select(r.index)
	if r.ui.saveErr == nil {
		r.ui.focusBody()
	}
}

func (r *noteRow) TappedSecondary(event *fyne.PointEvent) {
	if !r.ui.retrySave() {
		return
	}
	r.Tapped(event)
	widget.ShowPopUpMenuAtPosition(r.ui.actions(), r.ui.w.Canvas(), event.AbsolutePosition)
}

func newRow() fyne.CanvasObject {
	row := &noteRow{
		stripe: canvas.NewRectangle(color.Transparent), background: canvas.NewRectangle(color.Transparent),
		title:   widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		snippet: widget.NewLabel(""), meta: caption(""), symbol: widget.NewIcon(nil),
	}
	row.stripe.SetMinSize(fyne.NewSize(3, 0))
	row.title.Truncation = fyne.TextTruncateEllipsis
	row.snippet.Truncation = fyne.TextTruncateEllipsis
	row.ExtendBaseWidget(row)
	return row
}

func (r *noteRow) CreateRenderer() fyne.WidgetRenderer {
	text := container.NewVBox(r.title, r.snippet, r.meta)
	body := container.NewBorder(nil, widget.NewSeparator(), nil, nil, inset(5, 6, 0, 8, text))
	symbol := inset(9, 0, 8, 1, container.NewVBox(r.symbol))
	row := container.NewBorder(nil, nil, container.NewHBox(r.stripe, symbol), nil, body)
	return widget.NewSimpleRenderer(container.NewStack(r.background, row))
}

func (r *noteRow) update(n notebook.Note, active bool) {
	if active {
		r.background.FillColor = subtle
		r.stripe.FillColor = blue
	} else {
		r.background.FillColor = color.Transparent
		r.stripe.FillColor = color.Transparent
	}
	r.stripe.Refresh()
	r.background.Refresh()
	if r.id == n.ID && r.updated == n.Updated && r.conflicted == n.HasConflict {
		return
	}
	r.id, r.updated, r.conflicted = n.ID, n.Updated, n.HasConflict
	name := "notes"
	if n.HasConflict {
		name = "warning"
	} else if n.Pinned {
		name = "pin-filled"
	}
	r.symbol.SetResource(theme.NewPrimaryThemedResource(icons.Resource(name)))
	r.title.SetText(n.Name())
	summary := markdown.ChecklistSummary(n.Text)
	if summary == "" {
		summary = markdown.Plain(n.Text)
	}
	r.snippet.SetText(summary)
	stamp := time.UnixMilli(n.Updated)
	date := stamp.Format("Jan 2, 2006")
	if n.Updated <= 1 {
		date = "Getting started"
	} else if stamp.YearDay() == time.Now().YearDay() && stamp.Year() == time.Now().Year() {
		date = stamp.Format("15:04")
	}
	if len(n.Tags) > 0 {
		date += "   ·   #" + strings.Join(n.Tags, "  #")
	}
	if n.HasConflict {
		date = "Conflict   ·   " + date
	}
	r.meta.SetText(date)
}
