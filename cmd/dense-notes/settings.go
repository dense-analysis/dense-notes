package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	densenotes "dense.notes"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func (ui *notesWindow) setSyncStatus(status string) {
	if ui.details != nil && ui.details.Text != status {
		ui.details.SetText(status)
	}
	text := "Git   " + status
	if ui.git.Text == text {
		return
	}
	ui.git.Importance = widget.LowImportance
	if status != "" && status != "Off" && !strings.HasPrefix(status, "Updated ") && !strings.HasPrefix(status, "Working") {
		ui.git.Importance = widget.DangerImportance
	}
	ui.git.SetText(text)
}

func (ui *notesWindow) syncStatus() {
	offline := ui.book.Settings().Repository == ""
	size := ui.w.Canvas().Size()
	width := min(float32(424), size.Width-80)
	message := widget.NewLabel("Your notes are saved on this device. Open Settings to sync with a Git repository.")
	message.Wrapping = fyne.TextWrapWord
	message.Resize(fyne.NewSize(width, 1))
	var content fyne.CanvasObject
	if offline {
		content = minimum(width, 0, message)
	} else {
		message.Selectable = true
		ui.details = message
		ui.poll()
		scroll := container.NewVScroll(message)
		scroll.SetMinSize(fyne.NewSize(width, min(64, size.Height-156)))
		content = scroll
	}
	d := newPanel(ui.w, "Git sync", content)
	d.closed = func() { ui.details = nil }
	settingsButton := widget.NewButton("Open Settings", func() {
		d.Hide()
		ui.settings()
	})
	closeButton := widget.NewButton("Close", d.Hide)
	if offline {
		settingsButton.Importance = widget.HighImportance
		d.actions(layout.NewSpacer(), closeButton, settingsButton)
	} else {
		d.actions(settingsButton, layout.NewSpacer(), closeButton)
	}
	d.Show()
}

func field(value, hint string) *widget.Entry {
	entry := widget.NewEntry()
	entry.SetPlaceHolder(hint)
	entry.SetText(value)
	return entry
}

func (ui *notesWindow) showLicense() {
	text := widget.NewLabel(densenotes.Notice + "\n" + densenotes.License)
	text.Wrapping = fyne.TextWrapWord
	text.Selectable = true
	scroll := container.NewVScroll(text)
	scroll.SetMinSize(fyne.NewSize(530, min(450, ui.w.Canvas().Size().Height-130)))
	d := newPanel(ui.w, "Credits and license", scroll)
	d.actions(layout.NewSpacer(), widget.NewButton("Close", d.Hide))
	d.Show()
}

func hint(value string) *widget.Label {
	label := caption(value)
	label.Truncation = fyne.TextTruncateOff
	label.Wrapping = fyne.TextWrapWord
	return label
}

func localPath(u fyne.URI) string {
	p := u.Path()
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

func (ui *notesWindow) settings() {
	next := ui.book.Settings()
	repo := field(next.Repository, "git@host:owner/notes.git")
	branch := field(next.Branch, "main")
	key := field(next.KeyPath, "~/.ssh/id_ed25519")
	days := field(strconv.Itoa(next.TrashDays), strconv.Itoa(notebook.DefaultTrashDays))
	browse := button("Browse", "folder", func() {
		dialog.ShowFileOpen(func(file fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, ui.w)
				return
			}
			if file == nil {
				return
			}
			defer file.Close()
			key.SetText(localPath(file.URI()))
		}, ui.w)
	})
	label := func(text string) fyne.CanvasObject { return inset(6, 2, 1, 0, heading(text, 13, ink)) }
	keyRow := container.NewBorder(nil, nil, nil, trailingAction(browse), key)
	git := container.NewVBox(
		heading("Git sync", 17, ink),
		hint("Use a private repository and the same notebook password on each device. Leave the address blank to work offline."),
		label("SSH repository"), repo,
		label("Branch"), branch,
		label("Private key"), keyRow,
		hint("Choose a dedicated SSH key without a passphrase. The first connection remembers the host."),
	)
	trash := container.NewBorder(nil, nil, heading("Trash retention (days)", 15, ink), minimum(82, 0, days))
	path := hint(ui.book.Folder())
	path.Selectable = true
	other := container.NewVBox(
		heading("Local notes", 17, ink),
		path,
		inset(6, 0, 0, 0, container.New(layout.NewRowWrapLayoutWithCustomPadding(buttonGap, buttonGap), ui.importButton, ui.exportButton)),
		inset(10, 8, 0, 0, widget.NewSeparator()),
		trash,
		hint("Minimum 1 day. Older notes in Trash are permanently deleted when you save."),
	)
	if ui.unlockWarning != "" {
		other.Add(hint(ui.unlockWarning))
	}
	size := ui.w.Canvas().Size()
	var panels fyne.CanvasObject
	if size.Width >= 765 {
		panels = container.NewGridWithColumns(2, inset(0, 0, 0, 16, git), inset(0, 0, 16, 0, other))
	} else {
		panels = container.NewVBox(git, inset(10, 10, 0, 0, widget.NewSeparator()), other)
	}
	mod := "Ctrl"
	if runtime.GOOS == "darwin" {
		mod = "⌘"
	}
	keys := hint(fmt.Sprintf("%[1]s+N  New note        %[1]s+F  Search        %[1]s+E  Toggle Markdown        %[1]s+S  Sync now", mod))
	content := inset(2, 0, 0, 8, container.NewVBox(panels, inset(8, 2, 0, 0, widget.NewSeparator()), keys))
	width := min(float32(880), size.Width-80)
	content.Resize(fyne.NewSize(width, 400))
	scroll := container.NewVScroll(content)
	scroll.SetMinSize(fyne.NewSize(420, 130))
	d := newPanel(ui.w, "Settings", scroll)
	d.closed = ui.poll
	save := widget.NewButton("Save settings", func() {
		n, err := strconv.Atoi(strings.TrimSpace(days.Text))
		if err != nil || n < notebook.MinTrashDays {
			ui.w.Canvas().Focus(days)
			dialog.ShowError(fmt.Errorf("keep notes in Trash for at least one day"), ui.w)
			return
		}
		next.TrashDays = n
		next.Repository = repo.Text
		next.Branch = branch.Text
		next.KeyPath = strings.TrimSpace(key.Text)
		if err := ui.book.Configure(next); err != nil {
			dialog.ShowError(err, ui.w)
			return
		}
		d.Hide()
	})
	save.Importance = widget.HighImportance
	credits := widget.NewButton("Credits and license", ui.showLicense)
	credits.Importance = widget.LowImportance
	d.actions(credits, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), save)
	d.Resize(fyne.NewSize(width+40, min(size.Height-36, d.MinSize().Height-130+content.MinSize().Height+4)))
	d.Show()
}
