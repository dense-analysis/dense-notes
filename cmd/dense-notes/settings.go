package main

import (
	"strings"

	densenotes "dense.notes"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func setJobLabel(label *widget.Label, name, status string) {
	text := name + "   " + status
	if label.Text == text {
		return
	}
	label.Importance = widget.LowImportance
	if status != "" && status != "Off" && !strings.HasPrefix(status, "Updated ") && !strings.HasPrefix(status, "Working") {
		label.Importance = widget.DangerImportance
	}
	label.SetText(text)
}

func (ui *notesWindow) syncStatus() {
	ui.details = widget.NewLabel("")
	ui.details.Wrapping = fyne.TextWrapWord
	ui.details.Selectable = true
	ui.poll()
	view := container.NewVScroll(ui.details)
	view.SetMinSize(fyne.NewSize(420, 130))
	d := dialog.NewCustom("Sync and backup", "Close", view, ui.w)
	d.SetOnClosed(func() { ui.details = nil })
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
	dialog.ShowCustom("Credits and license", "Close", scroll, ui.w)
}

func (ui *notesWindow) settings() {
	current := ui.book.Settings()
	repo := field(current.Repository, "git@host:owner/notes.git")
	branch := field(current.Branch, "main")
	key := field(current.KeyPath, "~/.ssh/id_ed25519")
	fp := field(current.Fingerprint, "SHA256:… or leave blank for known_hosts")
	drive := field(current.Drive, "Name from rclone config")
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
			key.SetText(file.URI().Path())
		}, ui.w)
	})
	keyRow := container.NewBorder(nil, nil, nil, browse, key)
	form := widget.NewForm(
		widget.NewFormItem("SSH repository", repo),
		widget.NewFormItem("Branch", branch),
		widget.NewFormItem("Private key", keyRow),
		widget.NewFormItem("Host fingerprint", fp),
	)
	help := func(text string) *widget.Label {
		label := caption(text)
		label.Truncation = fyne.TextTruncateOff
		label.Wrapping = fyne.TextWrapWord
		return label
	}
	path := help(ui.book.Folder())
	path.Selectable = true
	content := container.NewVBox(
		heading("Local notes", 15, ink), path,
		widget.NewSeparator(),
		heading("Git sync", 15, ink),
		help("Leave the repository blank to work locally. Use a private repository and a dedicated key without a passphrase. Notes and backups are plain text."),
		form,
		widget.NewSeparator(),
		heading("Google Drive backup", 15, ink),
		help("Optional. Configure a Google Drive remote in rclone, then enter its name without a colon. The app uploads a daily ZIP to Dense Notes."),
		widget.NewForm(widget.NewFormItem("Drive remote", drive)),
		widget.NewSeparator(),
		heading("Keyboard shortcuts", 15, ink),
		help("Use Ctrl or ⌘ with N for a new note, F for search, E to toggle the preview, Shift+E for live preview and S to sync."),
		widget.NewSeparator(),
		widget.NewButton("Credits and license", ui.showLicense),
	)
	scroll := container.NewVScroll(inset(4, 8, 10, 12, content))
	scroll.SetMinSize(fyne.NewSize(510, min(456, ui.w.Canvas().Size().Height-130)))
	d := dialog.NewCustomWithoutButtons("Settings", scroll, ui.w)
	save := widget.NewButton("Save settings", func() {
		next := notebook.Settings{Repository: repo.Text, Branch: branch.Text, KeyPath: strings.TrimSpace(key.Text), Fingerprint: fp.Text, Drive: drive.Text}
		if err := ui.book.Configure(next); err != nil {
			dialog.ShowError(err, ui.w)
			return
		}
		d.Hide()
		ui.poll()
	})
	save.Importance = widget.HighImportance
	d.SetButtons([]fyne.CanvasObject{container.NewHBox(layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), save)})
	d.Show()
}
