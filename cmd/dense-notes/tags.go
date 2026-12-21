package main

import (
	"errors"
	"slices"
	"strings"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// Keep the editor reachable even when a note has more tags than fit the pane.
type tagLayout struct{}

func (tagLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(205, max(objects[0].MinSize().Height, objects[1].MinSize().Height))
}

func (tagLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	chips, entry := objects[0], objects[1]
	width := min(chips.(*container.Scroll).Content.MinSize().Width, max(0, size.Width-205-buttonGap))
	chips.Resize(fyne.NewSize(width, size.Height))
	if width > 0 {
		width += buttonGap
	}
	entry.Move(fyne.NewPos(width, 0))
	entry.Resize(fyne.NewSize(size.Width-width, size.Height))
}

func (ui *notesWindow) tagEditor() fyne.CanvasObject {
	ui.chips = buttonRow()
	ui.tagScroll = container.NewHScroll(ui.chips)
	ui.tags = ui.input()
	ui.tags.Icon = icon("hashtag")
	ui.tags.SetPlaceHolder("Add tag and press Enter")
	ui.tags.OnSubmitted = func(string) { ui.commitTags() }
	ui.tags.onBlur = ui.commitTags
	ui.tags.OnChanged = func(s string) {
		if !ui.loading && s != "" {
			ui.draftingTag = true
			if strings.HasSuffix(s, ",") {
				ui.commitTags()
			}
		}
	}
	choose := button("", "arrow-down", nil)
	choose.OnTapped = func() {
		ui.commitTags()
		menu := fyne.NewMenu("Add existing tag")
		for _, tag := range ui.book.Tags() {
			if !slices.Contains(ui.selected.Tags, tag) {
				menu.Items = append(menu.Items, fyne.NewMenuItem(tag, func() { ui.addTags([]string{tag}) }))
			}
		}
		if len(menu.Items) == 0 {
			ui.w.Canvas().Focus(ui.tags)
			return
		}
		ui.popup(menu, ui.tags)
	}
	ui.tags.ActionItem = choose
	ui.tagBar = container.New(tagLayout{}, ui.tagScroll, ui.tags)
	return ui.tagBar
}

func (ui *notesWindow) commitTags() {
	ui.draftingTag = false
	if ui.loading || ui.tags.Text == "" || ui.selected.ID == "" {
		return
	}
	tags := notebook.ParseTags(ui.tags.Text)
	ui.tags.SetText("")
	ui.addTags(tags)
}

func (ui *notesWindow) addTags(tags []string) {
	count := len(ui.selected.Tags)
	for _, tag := range tags {
		if !slices.Contains(ui.selected.Tags, tag) {
			ui.selected.Tags = append(ui.selected.Tags, tag)
		}
	}
	if count != len(ui.selected.Tags) {
		ui.save()
		ui.updateTags()
		ui.tagScroll.ScrollToOffset(fyne.NewPos(ui.chips.MinSize().Width, 0))
	}
}

func (ui *notesWindow) updateTags() {
	ui.chips.Objects = nil
	for i, tag := range ui.selected.Tags {
		label := widget.NewButton(tag, func() { ui.renameTag(i) })
		label.Importance = widget.LowImportance
		remove := button("", "close", func() {
			ui.selected.Tags = slices.Delete(ui.selected.Tags, i, i+1)
			ui.save()
			ui.updateTags()
		})
		bg := canvas.NewRectangle(colors.subtle)
		bg.CornerRadius = 6
		chip := container.NewStack(bg, buttonRow(label, remove))
		ui.chips.Objects = append(ui.chips.Objects, chip)
	}
	ui.tagBar.Refresh()
}

func (ui *notesWindow) renameTag(index int) {
	tags := ui.selected.Tags
	name := widget.NewEntry()
	name.SetText(tags[index])
	name.AlwaysShowValidationError = true
	name.Validator = func(text string) error {
		if strings.Contains(text, ",") {
			return errors.New("Enter one tag at a time")
		}
		values := notebook.ParseTags(text)
		if len(values) == 0 {
			return errors.New("Enter a tag name")
		}
		if values[0] != tags[index] && slices.Contains(tags, values[0]) {
			return errors.New("This note already has that tag")
		}
		return nil
	}
	field := widget.NewFormItem("Name", name)
	field.HintText = "Only this note will change"
	edit := dialog.NewForm("Edit tag", "Save", "Cancel", []*widget.FormItem{field}, func(ok bool) {
		if !ok || name.Validate() != nil {
			return
		}
		next := notebook.ParseTags(name.Text)[0]
		if tags[index] != next {
			tags[index] = next
			ui.save()
			ui.updateTags()
		}
	}, ui.w)
	name.OnSubmitted = func(string) { edit.Submit() }
	edit.Resize(fyne.NewSize(380, 170))
	edit.Show()
	ui.w.Canvas().Focus(name)
	name.TypedShortcut(&fyne.ShortcutSelectAll{})
}
