package main

import (
	"fmt"
	"strings"
	"time"

	"dense.notes/packages/clipboard"
	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type input struct {
	ui *notesWindow
	widget.Entry
	doc     *document
	onBlur  func()
	onFocus func()
	inner   fyne.CanvasObject
	shift   bool
	live    *liveRenderer
	focused bool
	anchor  int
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
	if d := e.noteHistory(); d != nil && d.historyShortcut(shortcut) {
		return
	}
	e.ui.commands.TypedShortcut(shortcut)
	if e.doc != nil {
		if s, ok := shortcut.(*desktop.CustomShortcut); ok && s.Modifier == fyne.KeyModifierShortcutDefault {
			switch s.KeyName {
			case fyne.KeyB:
				e.doc.format("bold")
				return
			case fyne.KeyI:
				e.doc.format("italic")
				return
			}
		}
		switch s := shortcut.(type) {
		case *fyne.ShortcutCopy:
			e.doc.copySelection(s.Clipboard, false)
			return
		case *fyne.ShortcutCut:
			e.doc.copySelection(s.Clipboard, true)
			return
		case *fyne.ShortcutSelectAll:
			e.anchor = 0
			if !e.doc.source && e.doc.cell == nil {
				e.doc.selectRange(0, len(e.doc.ui.selected.Text))
				return
			}
		}
	}
	paste, ok := shortcut.(*fyne.ShortcutPaste)
	if !ok || !e.MultiLine {
		if ok && e == e.ui.title {
			e.ui.doc.lastEdit = time.Time{}
			defer func() { e.ui.doc.lastEdit = time.Time{} }()
		}
		e.Entry.TypedShortcut(shortcut)
		return
	}
	// Asking wl-paste for HTML can temporarily take keyboard focus and
	// invalidate GLFW's Wayland offer. Read its text while we still have it.
	plain := pasteText{paste.Clipboard, paste.Clipboard.Content()}
	rich := ""
	if !paste.Secondary {
		rich = clipboard.HTML()
	}
	e.paste(plain, rich)
}

func (e *input) paste(content fyne.Clipboard, rich string) {
	plain := content.Content()
	text := strings.ReplaceAll(markdown.Paste(plain, rich), "\r\n", "\n")
	if text == "" {
		return
	}
	expanded := e.doc != nil && e.doc.editRange()
	if e.doc != nil {
		e.doc.lastEdit = time.Time{}
	}
	if e.doc != nil && e.doc.cell != nil {
		text = strings.NewReplacer("\r\n", "<br>", "\n", "<br>", "\r", "<br>").Replace(text)
	}
	e.Entry.TypedShortcut(&fyne.ShortcutPaste{Clipboard: pasteText{content, text}})
	if e.doc != nil {
		e.doc.lastEdit = time.Time{}
		defer e.doc.reveal()
	}
	if e.doc != nil && e.doc.cell == nil && !e.doc.source && (strings.Contains(text, "\n") || (e.Text == text || e.doc.ui.selected.Text == text) && formattedLine(text)) {
		e.doc.afterPaste()
	} else if expanded {
		e.doc.place(e.doc.cursor(), false)
	}
}

// A single pasted Markdown task should be clickable immediately. Pasting
// ordinary text leaves the insertion point in the same paragraph.
func formattedLine(line string) bool {
	for _, block := range markdown.Parse(line) {
		if block.Kind != "paragraph" {
			return true
		}
		for _, run := range block.Runs {
			if run.URL != "" {
				return true
			}
		}
	}
	return false
}

func (ui *notesWindow) input() *input {
	entry := &input{ui: ui}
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
	ui.title.OnSubmitted = func(string) { ui.focusBody() }
	tags := ui.tagEditor()
	ui.doc = newDocument(ui)
	ui.title.onFocus = ui.doc.finishBlock
	ui.tags.onFocus = ui.doc.finishBlock
	ui.pin = button("", "pin", func() {
		ui.selected.Pinned = !ui.selected.Pinned
		ui.save()
		ui.updatePin()
		ui.refreshAfterEdit()
	})
	ui.modeButton = button("Markdown", "code", ui.toggleSource)
	ui.more = button("", "more", func() {
		if ui.retrySave() {
			ui.popup(ui.actions(), ui.more)
		}
	})
	actions := buttonRow(ui.modeButton, ui.pin, ui.more)
	title := container.NewBorder(nil, nil, nil, trailingAction(actions), cleanEntry(ui.title, 21))
	ui.resolve = button("Resolve conflict", "warning", ui.resolveConflict)
	ui.resolve.Importance = widget.HighImportance
	ui.resolve.Hide()
	tools := container.NewBorder(nil, nil, nil, trailingAction(ui.doc.historyButtons()), ui.doc.toolbar())
	top := inset(buttonMargin, buttonGap-theme.Padding(), buttonMargin, buttonMargin,
		container.New(layout.NewCustomPaddedVBoxLayout(buttonGap), title, tags, tools, ui.resolve))
	header := container.NewVBox(top, widget.NewSeparator())
	ui.saved = lineCaption("Saved locally")
	ui.stats = lineCaption("")
	ui.stats.Alignment = fyne.TextAlignTrailing
	status := container.NewGridWithColumns(2, ui.saved, ui.stats)
	footer := container.NewVBox(widget.NewSeparator(), inset(3, 3, 11, 11, status))

	ui.editor = container.NewBorder(header, footer, nil, nil, ui.doc.scroll)
	create := button("New note", "add", ui.create)
	create.Importance = widget.HighImportance
	ui.empty = container.NewCenter(container.NewVBox(heading("No note selected", 18, colors.neutral), inset(10, 0, 12, 12, create)))
	return minimum(385, 420, container.NewStack(ui.editor, ui.empty))
}

func (ui *notesWindow) showNote(n notebook.Note) {
	if ui.selected.ID != n.ID && ui.doc.source {
		ui.setSourceMode(false)
	}
	ui.doc.openHistory(ui.selected, n)
	ui.loadNote(n)
}

func (ui *notesWindow) loadNote(n notebook.Note) {
	// Fyne treats the CR as a separate character, allowing End and Enter
	// to split a CRLF pair. Normalize the editor copy only. The revision
	// still identifies the original bytes until the user actually edits.
	n.Text = strings.ReplaceAll(n.Text, "\r\n", "\n")
	ui.selected = n
	ui.draftingTag = false
	ui.doc.fields = fieldsOf(n)
	ui.doc.updateHistoryButtons()
	ui.updateConflict()
	ui.saveErr = nil
	if n.ID == "" {
		switch ui.w.Canvas().Focused() {
		case ui.body, ui.title, ui.tags:
			ui.w.Canvas().Unfocus()
		}
		ui.doc.reset()
		ui.editor.Hide()
		ui.empty.Show()
		return
	}
	ui.empty.Hide()
	ui.editor.Show()
	ui.loading = true
	ui.title.SetText(n.Title)
	ui.tags.SetText("")
	ui.updateTags()
	ui.saved.Importance = widget.LowImportance
	ui.saved.SetText("Saved locally")
	ui.loading = false
	ui.updatePin()
	ui.doc.reset()
	ui.updateStats()
}

func (ui *notesWindow) updatePin() {
	if ui.selected.Pinned {
		ui.pin.SetIcon(theme.NewPrimaryThemedResource(icon("pin-filled")))
	} else {
		ui.pin.SetIcon(icon("pin"))
	}
}

func (ui *notesWindow) focusBody() {
	if ui.selected.ID != "" {
		ui.w.Canvas().Focus(ui.body)
	}
}

func (ui *notesWindow) setSourceMode(source bool) {
	ui.doc.source = source
	setSourceButton(ui.modeButton, source)
}

func setSourceButton(toggle *widget.Button, source bool) {
	if source {
		toggle.SetText("Formatted")
		toggle.SetIcon(icon("markdown"))
	} else {
		toggle.SetText("Markdown")
		toggle.SetIcon(icon("code"))
	}
}

func (ui *notesWindow) toggleSource() {
	if ui.selected.ID == "" {
		return
	}
	pos := ui.doc.cursor()
	ui.setSourceMode(!ui.doc.source)
	if ui.doc.source {
		if ui.doc.from == len(ui.selected.Text) {
			pos = 0
		}
		ui.doc.place(pos, false)
		ui.doc.reveal()
	} else {
		// Render the whole note, including the block that contained the caret.
		ui.doc.place(len(ui.selected.Text), true)
	}
	ui.focusBody()
}

func (ui *notesWindow) updateStats() {
	count := 0
	for range strings.FieldsSeq(ui.selected.Text) {
		count++
	}
	words := fmt.Sprintf("%d words", count)
	if count == 1 {
		words = "1 word"
	}
	value := words + "   ·   Markdown"
	if ui.stats.Text != value {
		ui.stats.SetText(value)
	}
}

func (ui *notesWindow) actions() *fyne.Menu {
	n := ui.selected
	photo := fyne.NewMenuItem("Insert image…", ui.doc.pickImage)
	photo.Icon = theme.MediaPhotoIcon()
	menu := fyne.NewMenu("Note actions",
		photo,
		menuItem("Copy Markdown", "copy", func() { fyne.CurrentApp().Clipboard().SetContent(n.Text) }),
		menuItem("Version history…", "history", ui.versionHistory),
		menuItem("Duplicate", "notes", func() {
			copied := notebook.New(n.Tags...)
			copied.Title = n.Name() + " (copy)"
			copied.Text = n.Text
			ui.view = "All notes"
			ui.insert(copied)
		}),
		fyne.NewMenuItemSeparator(),
	)
	if n.HasConflict {
		menu.Items = append(menu.Items, menuItem("Resolve conflict…", "warning", ui.resolveConflict))
	}
	if n.Trashed {
		menu.Items = append(menu.Items,
			menuItem("Restore", "restore", func() { ui.selected.Trashed = false; ui.save(); ui.refreshAfterEdit() }),
			menuItem("Delete permanently…", "trash", func() {
				d := dialog.NewConfirm("Delete note permanently?", "This removes the note from your notebook and the next Git snapshot.", func(ok bool) {
					if !ok {
						return
					}
					if err := ui.book.Delete(n); err != nil {
						dialog.ShowError(err, ui.w)
						return
					}
					ui.doc.editHistory = editHistory{}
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
			menuItem(label, symbol, func() {
				ui.selected.Archived = !n.Archived
				if ui.selected.Archived {
					ui.saveMove()
				} else {
					ui.save()
					ui.refreshAfterEdit()
				}
			}),
			menuItem("Move to trash", "trash", func() { ui.selected.Trashed = true; ui.saveMove() }),
		)
	}
	return menu
}

// Keep the source list active when archiving or trashing a note.
func (ui *notesWindow) saveMove() {
	ui.save()
	if ui.saveErr == nil {
		ui.w.Canvas().Focus(ui.list)
		ui.refresh(false)
	}
}

// Follow the note when undoing, redoing or restoring a version.
func (ui *notesWindow) refreshAfterEdit() {
	if ui.saveErr != nil {
		return
	}
	switch {
	case ui.selected.Trashed:
		ui.view = "Trash"
	case ui.selected.Archived:
		ui.view = "Archived"
	case ui.view == "Trash" || ui.view == "Archived":
		ui.view = "All notes"
	}
	if ui.w.Canvas().Focused() != ui.title {
		ui.focusBody()
	}
	ui.refresh(false)
}

// Leave search and unfinished tag input on the native entry's own undo stack.
func (e *input) noteHistory() *document {
	if e == e.ui.search || e == e.ui.tags && e.ui.draftingTag {
		return nil
	}
	return e.ui.doc
}

// Use the document undo stack and selection for the context menu too.
func (e *input) TappedSecondary(event *fyne.PointEvent) {
	d := e.noteHistory()
	if d == nil {
		e.Entry.TappedSecondary(event)
		return
	}
	clipboard := fyne.CurrentApp().Clipboard()
	menu := fyne.NewMenu("Edit")
	add := func(label string, shortcut fyne.Shortcut, available bool) {
		item := fyne.NewMenuItem(label, func() { e.TypedShortcut(shortcut) })
		item.Disabled = !available
		menu.Items = append(menu.Items, item)
	}
	add("Undo", &fyne.ShortcutUndo{}, len(d.undoStack) > 0)
	add("Redo", &fyne.ShortcutRedo{}, len(d.redoStack) > 0)
	menu.Items = append(menu.Items, fyne.NewMenuItemSeparator())
	selected := e.doc != nil && d.span != nil || e.SelectedText() != ""
	add("Cut", &fyne.ShortcutCut{Clipboard: clipboard}, selected)
	add("Copy", &fyne.ShortcutCopy{Clipboard: clipboard}, selected)
	add("Paste", &fyne.ShortcutPaste{Clipboard: clipboard}, true)
	add("Select all", &fyne.ShortcutSelectAll{}, e.Text != "" || e.doc != nil && d.ui.selected.Text != "")
	widget.ShowPopUpMenuAtPosition(menu, d.ui.w.Canvas(), event.AbsolutePosition)
}
