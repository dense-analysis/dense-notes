package main

import (
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strings"

	"dense.notes/packages/icons"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// The visible label and count sit over the button so long tag names can
// truncate without forcing a wider sidebar.
type navButton struct {
	widget.Button
	name string
}

func (b *navButton) AccessibilityLabel() string { return b.name }

func (ui *notesWindow) navigation() {
	// Compute every count in a single pass through the active notes.
	counts := map[string]int{"Archived": len(ui.book.List("Archived", "")), "Trash": len(ui.book.List("Trash", ""))}
	for _, n := range ui.book.List("All notes", "") {
		counts["All notes"]++
		if n.Pinned {
			counts["Pinned"]++
		}
		if len(n.Tags) == 0 {
			counts["Untagged"]++
		}
		for _, tag := range n.Tags {
			counts["#"+tag]++
		}
	}
	if ui.navView == ui.view && maps.Equal(counts, ui.counts) {
		return
	}
	ui.navView = ui.view
	ui.counts = counts
	nav := container.NewVBox()
	logo := canvas.NewImageFromResource(icons.Resource("logo"))
	logo.SetMinSize(fyne.NewSquareSize(28))
	logo.FillMode = canvas.ImageFillContain
	header := container.NewHBox(logo, inset(0, 0, 5, 0, heading("Dense Notes", 17, ink)))
	nav.Add(inset(15, 16, 8, 8, header))

	link := func(view, symbol string) fyne.CanvasObject {
		name := strings.TrimPrefix(view, "#")
		active := view == ui.view
		fg := theme.ColorNameForeground
		if active {
			fg = theme.ColorNamePrimary
		}
		text := widget.NewLabel(name)
		text.Truncation = fyne.TextTruncateEllipsis
		text.TextStyle.Bold = active
		if active {
			text.Importance = widget.HighImportance
		}
		count := canvas.NewText(fmt.Sprint(counts[view]), neutral)
		count.TextSize = 12
		row := container.NewBorder(nil, nil, widget.NewIcon(theme.NewColoredResource(icons.Resource(symbol), fg)), count, text)
		bg := canvas.NewRectangle(color.Transparent)
		if active {
			bg.FillColor = color.White
		}
		bg.CornerRadius = 6
		hit := &navButton{name: name}
		hit.Importance = widget.LowImportance
		hit.OnTapped = func() { ui.changeView(view) }
		hit.ExtendBaseWidget(hit)
		return container.NewStack(bg, hit, inset(2, 2, 9, 11, row))
	}
	nav.Add(link("All notes", "notes"))
	nav.Add(link("Pinned", "pin"))
	nav.Add(link("Untagged", "hashtag-off"))
	nav.Add(link("Archived", "archive"))
	nav.Add(link("Trash", "trash"))
	addTag := button("", "add", ui.addTag)
	nav.Add(inset(13, 0, 9, 2, container.NewBorder(nil, nil, nil, addTag, heading("Tags", 13, neutral))))
	tags := ui.book.Tags()
	for _, tag := range tags {
		nav.Add(link("#"+tag, "hashtag"))
	}
	if len(tags) == 0 {
		help := caption("Add tags to organize notes")
		help.Wrapping = fyne.TextWrapWord
		nav.Add(inset(0, 0, 6, 4, help))
	}
	items := container.NewVScroll(inset(0, 8, 8, 8, nav))
	items.SetMinSize(fyne.NewSize(168, 230))
	settings := button("Settings", "settings", ui.settings)
	settings.Alignment = widget.ButtonAlignLeading
	sync := button("", "sync", func() { ui.book.Run(); ui.poll(); ui.syncStatus() })
	if ui.git == nil {
		ui.git = caption("")
		ui.drive = caption("")
	}
	status := container.NewVBox(ui.git, ui.drive)
	footer := container.NewVBox(widget.NewSeparator(), container.NewBorder(nil, nil, nil, sync, settings), status)
	side := container.NewBorder(nil, inset(0, 8, 8, 8, footer), nil, nil, items)
	ui.side.Objects = []fyne.CanvasObject{canvas.NewRectangle(sidebar), side}
	ui.side.Refresh()
}

func (ui *notesWindow) addTag() {
	input := widget.NewEntry()
	input.SetPlaceHolder("Tag name")
	existing := ui.selected.ID != "" && !ui.selected.Trashed && !ui.selected.Archived
	label := "New note with tag"
	if existing {
		label = "Tag current note"
	}
	d := dialog.NewCustomConfirm(label, "Add", "Cancel", minimum(340, 0, input), func(ok bool) {
		if !ok || !ui.retrySave() {
			return
		}
		tags := notebook.ParseTags(input.Text)
		if len(tags) == 0 {
			return
		}
		if !existing {
			ui.view = "All notes"
			ui.insert(notebook.New(tags...))
			return
		}
		for _, tag := range tags {
			if !slices.Contains(ui.selected.Tags, tag) {
				ui.selected.Tags = append(ui.selected.Tags, tag)
			}
		}
		ui.tags.SetText(strings.Join(ui.selected.Tags, ", "))
	}, ui.w)
	input.OnSubmitted = func(string) { d.Confirm() }
	d.Show()
	ui.w.Canvas().Focus(input)
}
