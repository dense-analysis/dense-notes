package main

import (
	"fmt"
	"strings"

	"dense.notes/packages/clipboard"
	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type input struct {
	commands *fyne.ShortcutHandler
	widget.Entry
	onRichPaste func()
}

// Use Entry's insertion path so selection, undo, keyboard and context-menu
// paste all behave identically. Leave the user's clipboard untouched.
type pasteText struct {
	fyne.Clipboard
	text string
}

func (p pasteText) Content() string { return p.text }

func (e *input) TypedShortcut(shortcut fyne.Shortcut) {
	// Fyne routes shortcuts to either the focused entry or the canvas.
	e.commands.TypedShortcut(shortcut)
	paste, ok := shortcut.(*fyne.ShortcutPaste)
	if !ok || !e.MultiLine {
		e.Entry.TypedShortcut(shortcut)
		return
	}
	rich := ""
	if !paste.Secondary {
		rich = clipboard.HTML()
	}
	e.paste(paste.Clipboard, rich)
}

func (e *input) paste(content fyne.Clipboard, rich string) {
	plain := content.Content()
	text := markdown.Paste(plain, rich)
	if text == "" {
		return
	}
	e.Entry.TypedShortcut(&fyne.ShortcutPaste{Clipboard: pasteText{content, text}})
	if rich != "" || text != plain {
		e.onRichPaste()
	}
}

func (ui *notesWindow) input() *input {
	entry := &input{commands: &ui.commands}
	entry.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	entry.ExtendBaseWidget(entry)
	return entry
}

func (ui *notesWindow) noteEditor() fyne.CanvasObject {
	ui.title = ui.input()
	ui.title.TextStyle.Bold = true
	ui.title.SetPlaceHolder("Untitled")
	ui.title.OnChanged = func(s string) {
		if !ui.loading {
			ui.selected.Title = s
			ui.save()
		}
	}
	ui.title.OnSubmitted = func(string) { ui.showMode("edit") }
	ui.tags = ui.input()
	ui.tags.Icon = icon("hashtag")
	ui.tags.SetPlaceHolder("Add tags, separated by commas")
	ui.tags.OnChanged = func(s string) {
		if !ui.loading {
			ui.selected.Tags = notebook.ParseTags(s)
			ui.save()
		}
	}
	ui.tags.OnSubmitted = func(string) { ui.showMode("edit") }

	ui.body = ui.input()
	ui.body.MultiLine = true
	ui.body.Wrapping = fyne.TextWrapWord

	ui.body.SetPlaceHolder("Write in Markdown…")
	ui.body.OnChanged = func(s string) {
		if ui.loading {
			return
		}
		ui.selected.Text = s
		ui.save()
		ui.updateBody()
	}
	ui.body.onRichPaste = func() {
		if ui.mode == "edit" {
			ui.showMode("split")
		}
	}

	ui.pin = button("", "pin", func() {
		ui.selected.Pinned = !ui.selected.Pinned
		ui.save()
		ui.updatePin()
		if ui.saveErr == nil {
			ui.refresh(false)
		}
	})
	ui.modeButton = button("Edit", "pencil", ui.togglePreview)
	ui.more = button("", "more", func() {
		if ui.retrySave() {
			ui.popup(ui.actions(), ui.more)
		}
	})
	actions := container.NewHBox(inset(0, 0, 0, 7, ui.modeButton), ui.pin, ui.more)
	title := container.NewBorder(nil, nil, nil, actions, cleanEntry(ui.title, 21))
	top := inset(10, 5, 13, 12, container.NewVBox(title, cleanEntry(ui.tags, 13)))
	header := container.NewVBox(top, widget.NewSeparator())
	ui.saved = caption("Saved locally")
	ui.stats = caption("")
	ui.stats.Alignment = fyne.TextAlignTrailing
	status := container.NewGridWithColumns(2, ui.saved, ui.stats)
	footer := container.NewVBox(widget.NewSeparator(), inset(3, 3, 11, 11, status))

	ui.preview = container.NewVScroll(container.NewVBox())
	ui.content = container.NewHSplit(inset(8, 8, 14, 12, cleanEntry(ui.body, 16)), ui.preview)
	ui.editor = container.NewBorder(header, footer, nil, nil, ui.content)
	create := button("New note", "add", ui.create)
	create.Importance = widget.HighImportance
	ui.empty = container.NewCenter(container.NewVBox(heading("No note selected", 18, neutral), inset(10, 0, 12, 12, create)))
	return minimum(385, 420, container.NewStack(ui.editor, ui.empty))
}

func (ui *notesWindow) showNote(n notebook.Note) {
	ui.selected = n
	ui.saveErr = nil
	if n.ID == "" {
		ui.editor.Hide()
		ui.empty.Show()
		return
	}
	ui.empty.Hide()
	ui.editor.Show()
	ui.loading = true
	ui.title.SetText(n.Title)
	ui.tags.SetText(strings.Join(n.Tags, ", "))
	ui.body.CursorRow, ui.body.CursorColumn = 0, 0
	ui.body.SetText(n.Text)
	ui.saved.Importance = widget.LowImportance
	ui.saved.SetText("Saved locally")
	ui.loading = false
	ui.updatePin()
	ui.showMode("preview")
	ui.preview.ScrollToTop()
}

func (ui *notesWindow) updatePin() {
	if ui.selected.Pinned {
		ui.pin.SetIcon(theme.NewPrimaryThemedResource(icon("pin-filled")))
	} else {
		ui.pin.SetIcon(icon("pin"))
	}
}

func (ui *notesWindow) togglePreview() {
	if ui.mode == "preview" {
		ui.showMode("edit")
	} else {
		ui.showMode("preview")
	}
}

func (ui *notesWindow) showMode(mode string) {
	if ui.selected.ID == "" {
		return
	}
	ui.mode = mode
	if mode == "preview" {
		if ui.w.Canvas().Focused() == ui.body {
			ui.w.Canvas().Unfocus()
		}
		ui.content.Leading.Hide()
		ui.modeButton.SetText("Edit")
		ui.modeButton.SetIcon(icon("pencil"))
	} else {
		ui.content.Leading.Show()
		ui.modeButton.SetText("Preview")
		ui.modeButton.SetIcon(icon("eye"))
	}
	if mode == "edit" {
		ui.preview.Hide()
	} else {
		ui.preview.Show()
	}
	ui.content.Refresh()
	ui.updateBody()
	if mode != "preview" {
		ui.w.Canvas().Focus(ui.body)
	}
}

func (ui *notesWindow) updateBody() {
	text := ui.selected.Text
	count := len(strings.Fields(text))
	words := fmt.Sprintf("%d words", count)
	if count == 1 {
		words = "1 word"
	}
	ui.stats.SetText(words + "   ·   Markdown")
	if ui.mode == "edit" {
		return
	}
	ui.preview.Content = render(text, func(offset int) {
		if ui.selected.Text == text {
			ui.body.SetText(markdown.Toggle(text, offset))
		}
	})
	ui.preview.Refresh()
}

func (ui *notesWindow) actions() *fyne.Menu {
	n := ui.selected
	menu := fyne.NewMenu("Note actions",
		menuItem("Edit Markdown", "pencil", func() { ui.showMode("edit") }),
		menuItem("Live preview", "window", func() { ui.showMode("split") }),
		menuItem("Preview", "eye", func() { ui.showMode("preview") }),
		fyne.NewMenuItemSeparator(),
		menuItem("Copy Markdown", "copy", func() { fyne.CurrentApp().Clipboard().SetContent(n.Text) }),
		menuItem("Duplicate", "notes", func() {
			copied := notebook.New(n.Tags...)
			copied.Title = n.Name() + " (copy)"
			copied.Text = n.Text
			ui.view = "All notes"
			ui.insert(copied)
		}),
		fyne.NewMenuItemSeparator(),
	)
	if n.Trashed {
		menu.Items = append(menu.Items,
			menuItem("Restore", "restore", func() { ui.selected.Trashed = false; ui.save(); ui.refreshAfterMove() }),
			menuItem("Delete permanently…", "trash", func() {
				d := dialog.NewConfirm("Delete note permanently?", "This removes the note from your notebook and the next Git snapshot.", func(ok bool) {
					if !ok {
						return
					}
					if err := ui.book.Delete(n); err != nil {
						dialog.ShowError(err, ui.w)
						return
					}
					ui.refresh(true)
				}, ui.w)
				d.SetConfirmText("Delete")
				d.SetConfirmImportance(widget.DangerImportance)
				d.Show()
			}),
		)
	} else {
		label, symbol := "Archive", "archive"
		if n.Archived {
			label, symbol = "Unarchive", "unarchive"
		}
		menu.Items = append(menu.Items,
			menuItem(label, symbol, func() { ui.selected.Archived = !n.Archived; ui.save(); ui.refreshAfterMove() }),
			menuItem("Move to trash", "trash", func() { ui.selected.Trashed = true; ui.save(); ui.refreshAfterMove() }),
		)
	}
	return menu
}

func (ui *notesWindow) refreshAfterMove() {
	if ui.saveErr == nil {
		ui.refresh(true)
	}
}
