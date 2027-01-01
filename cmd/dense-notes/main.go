// Dense Notes is a native, local-first desktop client.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	densenotes "dense.notes"
	"dense.notes/packages/icons"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func main() {
	registerDesktopIcon()
	// Background workers use fyne.Do for all UI updates. Opt in here
	// as well as in the release build so plain go builds skip Fyne's
	// stack inspection on every widget refresh.
	app.SetMetadata(fyne.AppMetadata{
		ID:         "app.densenotes",
		Name:       "Dense Notes",
		Version:    densenotes.Version(),
		Migrations: map[string]bool{"fyneDo": true},
	})
	a := app.New()
	colors = desktopPalette(a.Settings().ThemeVariant())
	a.Settings().SetTheme(notesTheme{Theme: theme.DefaultTheme()})
	a.SetIcon(icons.Resource("logo"))
	w := a.NewWindow(a.Metadata().Name)
	method := savedUnlock
	if len(os.Args) == 2 && os.Args[1] == "--password-stdin" {
		method = pipeUnlock
	}
	unlock := &unlockWindow{w: w, capture: windowCapture(w)}
	unlock.requestPassword(method, nil)
	w.Show()
	// Fyne creates the native window in Show. Protect the unlock form
	// before accepting input. showNotebook retries and handles any failure
	// before displaying notes, using settings read under the notebook lock.
	if unlock.capture.set != nil && notebook.DesktopScreenCaptureBlocked() {
		_ = unlock.capture.apply(true)
	}
	a.Run()
}

func (u *unlockWindow) showNotebook(b *notebook.Book, unlockStatus string, setup bool) {
	w := u.w
	w.SetOnClosed(b.Close)
	start := func() { startNotebook(w, b, unlockStatus, u.capture) }
	ready := start
	if setup {
		// Creation has persisted the notebook header. Even closing on
		// this screen will lead to an ordinary unlock next time.
		ready = func() { u.setupGit(b, start) }
	}
	// Ask Windows before drawing the first note. Keep the saved preference
	// if the OS declines it, so the next launch can try again.
	if err := u.capture.apply(b.Settings().BlockScreenCapture); err != nil {
		if u.capture.blocked {
			// An earlier preference still protects this window.
			ready()
			dialog.ShowError(err, w)
			return
		}
		d := dialog.NewConfirm("Screen capture protection unavailable",
			"Windows could not block screenshots and recordings.\nOpen notes without protection this time?", func(open bool) {
				if open {
					ready()
				} else {
					w.Close()
				}
			}, w)
		d.SetConfirmText("Open anyway")
		d.SetDismissText("Close")
		d.Show()
		return
	}
	ready()
}

func startNotebook(w fyne.Window, b *notebook.Book, unlockStatus string, capture captureControl) {
	ui := newWindow(w, b)
	ui.capture = capture
	if unlockStatus != "" {
		// Only report the fixed, user-facing summary. Provider errors may
		// contain private details and must never reach the terminal.
		fmt.Fprintln(os.Stderr, "Dense Notes automatic unlock failed.", unlockStatus)
		ui.showUnlockWarning(unlockStatus)
	}
	done := make(chan struct{})
	w.SetOnClosed(func() {
		close(done)
		ui.syncControl.setBusy(false)
		b.Close()
	})
	w.SetCloseIntercept(func() {
		if ui.doc.importing {
			dialog.ShowInformation("Adding images", "Wait for your images to finish saving before closing Dense Notes.", w)
			return
		}
		if ui.exportButton.Disabled() {
			dialog.ShowInformation("Export in progress", "Wait for the ZIP to finish before closing Dense Notes.", w)
			return
		}
		if ui.importButton.Disabled() {
			dialog.ShowInformation("Import in progress", "Wait for your notes to finish importing before closing Dense Notes.", w)
			return
		}
		if ui.retrySave() {
			w.Close()
		}
	})
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				fyne.Do(ui.poll)
			}
		}
	}()
}

// A failed save used to be visible only in Settings, leaving the next
// password request unexplained. Keep the notebook usable while displaying it.
func (ui *notesWindow) showUnlockWarning(message string) {
	ui.unlockWarning = message
	dismiss := widget.NewButton("Dismiss", nil)
	dismiss.Importance = widget.LowImportance
	row := container.NewBorder(nil, nil, nil, dismiss, hint(message))
	notice := container.NewVBox(inset(3, 0, 10, 10, row), widget.NewSeparator())
	content := container.NewBorder(notice, nil, nil, nil, ui.w.Content())
	dismiss.OnTapped = func() {
		notice.Hide()
		content.Refresh()
		ui.focusBody()
	}
	ui.w.SetContent(content)
	ui.focusBody()
}

type notesWindow struct {
	w        fyne.Window
	book     *notebook.Book
	view     string
	sortBy   string
	notes    []notebook.Note
	selected notebook.Note
	version  int64
	saveErr  error
	loading  bool
	commands fyne.ShortcutHandler
	capture  captureControl
	navView  string
	counts   map[string]int

	side, middle, editor, empty     *fyne.Container
	list                            *widget.List
	search, title, tags, body       *input
	group, count, saved, stats, git *lineLabel
	noMatches, details              *widget.Label
	syncControl                     *syncControl

	pin, modeButton, more, resolve *widget.Button
	undoButton, redoButton         *widget.Button
	importButton, exportButton     *widget.Button
	unlockWarning                  string
	doc                            *document
	chips, tagBar                  *fyne.Container
	tagScroll                      *container.Scroll
	draftingTag                    bool
}

func newWindow(w fyne.Window, b *notebook.Book) *notesWindow {
	ui := &notesWindow{w: w, book: b, view: "All notes", sortBy: "Modified"}
	ui.importButton = widget.NewButtonWithIcon(importLabel, theme.UploadIcon(), ui.confirmImport)
	ui.exportButton = widget.NewButtonWithIcon(exportLabel, icon("download"), ui.confirmExport)
	w.SetPadded(false)
	ui.side = container.NewStack()
	ui.middle = ui.noteList()
	navigation := paneSplit(ui.side, ui.middle, 200)
	panes := paneSplit(navigation, ui.noteEditor(), 532)
	sizeStartupWindow(w)
	w.SetContent(panes)
	w.SetOnDropped(ui.doc.dropImages)
	ui.bindShortcuts()
	ui.refresh(true)
	ui.focusBody()
	ui.poll()
	return ui
}

func (ui *notesWindow) bindShortcuts() {
	bind := func(key fyne.KeyName, action func()) {
		s := &desktop.CustomShortcut{KeyName: key, Modifier: fyne.KeyModifierShortcutDefault}
		ui.commands.AddShortcut(s, func(fyne.Shortcut) {
			if ui.w.Canvas().Overlays().Top() == nil {
				action()
			}
		})
		ui.w.Canvas().AddShortcut(s, ui.commands.TypedShortcut)
	}
	bind(fyne.KeyN, ui.create)
	bind(fyne.KeyComma, ui.settings)
	bind(fyne.KeyS, ui.syncNow)
	bind(fyne.KeyF, func() {
		ui.w.Canvas().Focus(ui.search)
		ui.search.TypedShortcut(&fyne.ShortcutSelectAll{})
	})
	bind(fyne.KeyE, ui.toggleSource)
	for _, shortcut := range []fyne.Shortcut{&fyne.ShortcutUndo{}, &fyne.ShortcutRedo{}, redoShortcut} {
		ui.w.Canvas().AddShortcut(shortcut, func(s fyne.Shortcut) {
			if ui.w.Canvas().Overlays().Top() == nil {
				ui.doc.historyShortcut(s)
			}
		})
	}
}

func (ui *notesWindow) poll() {
	s := ui.book.Status()
	ui.setSyncStatus(s.Git)
	if s.Version != ui.version && ui.saveErr == nil && ui.w.Canvas().Overlays().Top() == nil {
		ui.refresh(false)
	}
}

// Refresh navigation as local or incoming changes arrive. Preserve the active
// editor's selection and undo stack unless the note itself changed on disk.
func (ui *notesWindow) refresh(reset bool) {
	ui.version = ui.book.Status().Version
	ui.navigation()
	previous := ui.notes
	ui.notes = ui.book.ListSorted(ui.view, ui.search.Text, ui.sortBy)
	selected := func(n notebook.Note) bool { return n.ID == ui.selected.ID }
	idx := slices.IndexFunc(ui.notes, selected)
	// Do not switch notes underneath someone removing the active tag or
	// editing away the last occurrence of their search text.
	focus := ui.w.Canvas().Focused()
	editing := focus == ui.title || focus == ui.tags || focus == ui.body
	if reset || idx < 0 && !editing {
		if len(ui.notes) == 0 {
			ui.showNote(notebook.Note{})
		} else {
			idx = 0
			if !reset {
				// Keep the same row, or the previous one at the end of the list.
				idx = min(max(0, slices.IndexFunc(previous, selected)), len(ui.notes)-1)
			}
			ui.showNote(ui.notes[idx])
		}
	} else if idx >= 0 && (ui.notes[idx].Updated != ui.selected.Updated || ui.notes[idx].Revision != ui.selected.Revision) {
		ui.showNote(ui.notes[idx])
	} else if idx >= 0 {
		// A second version can arrive without changing the open note.
		ui.selected.HasConflict = ui.notes[idx].HasConflict
		ui.updateConflict()
	}
	ui.updateList(idx, reset)
}

func (ui *notesWindow) changeView(view string) {
	if !ui.retrySave() {
		return
	}
	ui.view = view
	ui.loading = true
	ui.search.SetText("")
	ui.loading = false
	ui.refresh(true)
}

func (ui *notesWindow) create() {
	if !ui.retrySave() {
		return
	}
	n := notebook.New()
	switch {
	case strings.HasPrefix(ui.view, "#"):
		n.Tags = []string{strings.TrimPrefix(ui.view, "#")}
	case ui.view == "Pinned":
		n.Pinned = true
	case ui.view == "Archived" || ui.view == "Trash":
		ui.view = "All notes"
	}
	ui.insert(n)
}

func (ui *notesWindow) insert(n notebook.Note) {
	saved, err := ui.book.Save(n)
	if err != nil {
		dialog.ShowError(err, ui.w)
		return
	}
	ui.loading = true
	ui.search.SetText("")
	ui.loading = false
	ui.showNote(saved)
	ui.refresh(false)
	ui.w.Canvas().Focus(ui.title)
}

// Never throw away a draft if the disk filled up or a permission changed.
func (ui *notesWindow) retrySave() bool {
	ui.commitTags()
	if ui.saveErr == nil {
		return true
	}
	ui.save()
	if ui.saveErr != nil {
		dialog.ShowError(ui.saveErr, ui.w)
		return false
	}
	return true
}

func (ui *notesWindow) save() {
	if ui.loading || ui.selected.ID == "" {
		return
	}
	ui.doc.recordFields()
	ui.doc.updateHistoryButtons()
	next, err := ui.book.Save(ui.selected)
	ui.saveErr = err
	if err != nil {
		ui.saved.Importance = widget.DangerImportance
		ui.saved.SetText("Save failed — " + err.Error())
		return
	}
	if next.ID != ui.selected.ID {
		ui.doc.fields = fieldsOf(next)
		ui.loading = true
		ui.title.SetText(next.Title)
		ui.loading = false
	}
	ui.selected = next
	ui.updateConflict()
	if ui.saved.Importance != widget.LowImportance || ui.saved.Text != "Saved locally" {
		ui.saved.Importance = widget.LowImportance
		ui.saved.SetText("Saved locally")
	}
}
