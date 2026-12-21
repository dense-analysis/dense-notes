package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

const exportLabel = "Export plaintext ZIP"

func (ui *notesWindow) confirmExport() {
	if !ui.retrySave() {
		return
	}
	d := dialog.NewConfirm("Export all notes as plaintext?",
		"This ZIP includes all notes and images, even archived notes and Trash.\nAnyone with a copy can read it. Choose a private folder.",
		func(ok bool) {
			if !ok {
				return
			}
			picker := dialog.NewFolderOpen(func(dir fyne.ListableURI, err error) {
				if err != nil {
					dialog.ShowError(err, ui.w)
				} else if dir != nil {
					ui.exportNotes(localPath(dir))
				}
			}, ui.w)
			picker.SetTitleText("Choose a folder for the plaintext ZIP")
			picker.SetConfirmText("Export here")
			picker.Show()
		}, ui.w)
	d.SetDismissText("Cancel")
	d.SetConfirmText("Choose folder")
	d.Show()
}

// Bound the number of queued UI updates when transferring large notebooks.
func zipProgress(button *widget.Button, action string) func(int, int) {
	var last time.Time
	return func(done, total int) {
		if done != total && time.Since(last) < 100*time.Millisecond {
			return
		}
		last = time.Now()
		fyne.Do(func() { button.SetText(fmt.Sprintf("%s %d of %d…", action, done, total)) })
	}
}

// The button stays disabled across Settings visits. The user can return
// to editing while the worker streams the snapshot to the chosen folder.
func (ui *notesWindow) exportNotes(folder string) {
	button := ui.exportButton
	button.Disable()
	button.SetText("Exporting…")
	go func() {
		path, err := exportZIP(ui.book, folder, zipProgress(button, "Exporting"))
		fyne.Do(func() {
			button.SetText(exportLabel)
			button.Enable()
			if err != nil {
				dialog.ShowError(fmt.Errorf("export failed: %w", err), ui.w)
				return
			}
			dialog.ShowInformation("Plaintext ZIP saved", path, ui.w)
		})
	}()
}

func exportZIP(book *notebook.Book, folder string, progress func(int, int)) (string, error) {
	if !filepath.IsAbs(folder) {
		return "", errors.New("choose a local folder for the export")
	}
	// Avoid leaving plaintext in notes/, even through a folder alias.
	notes, err := os.Stat(book.Folder())
	if err != nil {
		return "", err
	}
	folder, err = filepath.EvalSymlinks(folder)
	if err != nil {
		return "", err
	}
	for dir := folder; ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil {
			return "", err
		}
		if os.SameFile(notes, info) {
			return "", errors.New("choose a folder outside the encrypted notes directory")
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}

	// Write the final file directly. Never truncate an earlier export or
	// stage an additional copy of the unencrypted data.
	name := "Dense Notes " + time.Now().Format("2006-01-02") + "-" + rand.Text()[:8] + ".zip"
	path := filepath.Join(folder, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	created, err := file.Stat()
	if err == nil {
		err = book.ExportPlaintext(file, progress)
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		// A replacement at this path does not belong to this export.
		if info, statErr := os.Lstat(path); statErr == nil && os.SameFile(info, created) {
			err = errors.Join(err, os.Remove(path))
		}
		return "", err
	}
	return path, nil
}
