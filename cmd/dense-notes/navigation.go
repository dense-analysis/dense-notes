package main

import (
	"fmt"
	"image/color"
	"maps"
	"strings"

	"dense.notes/packages/icons"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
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
	nav := container.New(layout.NewCustomPaddedVBoxLayout(6))
	logo := canvas.NewImageFromResource(icons.Resource("logo"))
	logo.SetMinSize(fyne.NewSquareSize(28))
	logo.FillMode = canvas.ImageFillContain
	header := container.NewHBox(logo, inset(0, 0, 5, 0, heading("Dense Notes", 17, ink)))
	nav.Add(inset(15, 16, 4, 4, header))

	link := func(view, symbol string) fyne.CanvasObject {
		name := strings.TrimPrefix(view, "#")
		active := view == ui.view
		fg := theme.ColorNameForeground
		if active {
			fg = theme.ColorNamePrimary
		}
		text := singleLine(name)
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
	nav.Add(inset(13, 0, 9, 0, container.NewBorder(nil, nil, nil, addTag, heading("Tags", 13, neutral))))
	tags := ui.book.Tags()
	for _, tag := range tags {
		nav.Add(link("#"+tag, "hashtag"))
	}
	if len(tags) == 0 {
		help := caption("Add tags to organize notes")
		help.Wrapping = fyne.TextWrapWord
		help.Truncation = fyne.TextTruncateOff
		nav.Add(inset(0, 0, 6, 4, help))
	}
	items := container.NewVScroll(inset(0, buttonGap, buttonMargin, buttonMargin, nav))
	items.SetMinSize(fyne.NewSize(168, 230))
	settings := button("Settings", "settings", ui.settings)
	settings.Alignment = widget.ButtonAlignLeading
	sync := button("", "sync", func() {
		if ui.retrySave() {
			ui.book.Run()
			ui.syncStatus()
		}
	})
	if ui.git == nil {
		ui.git = lineCaption("")
		ui.drive = lineCaption("")
	}
	status := container.NewVBox(ui.git, ui.drive)
	footer := container.New(layout.NewCustomPaddedVBoxLayout(buttonGap), widget.NewSeparator(), container.NewBorder(nil, nil, nil, trailingAction(sync), settings), status)
	side := container.NewBorder(nil, inset(0, buttonMargin, buttonMargin, buttonMargin, footer), nil, nil, items)
	ui.side.Objects = []fyne.CanvasObject{canvas.NewRectangle(sidebar), side}
	ui.side.Refresh()
}

func (ui *notesWindow) addTag() {
	if ui.selected.ID == "" || ui.selected.Trashed || ui.selected.Archived {
		ui.changeView("All notes")
		ui.create()
	}
	if ui.selected.ID != "" {
		ui.w.Canvas().Focus(ui.tags)
	}
}
