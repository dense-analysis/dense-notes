package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

const importLabel = "Import ZIP"

func (ui *notesWindow) importPanel(title, text string) *panel {
	message := widget.NewLabel(text)
	width := min(float32(420), ui.w.Canvas().Size().Width-80)
	message.Wrapping = fyne.TextWrapWord
	message.Resize(fyne.NewSize(width, 1))
	return newPanel(ui.w, title, minimum(width, 0, message))
}

func (ui *notesWindow) confirmImport() {
	if !ui.retrySave() {
		return
	}
	d := ui.importPanel("Import notes from a ZIP?",
		"Choose a Dense Notes plaintext ZIP. Anyone with a copy can still read it. "+
			"Imported notes follow your saved sync and backup settings.\n\n"+
			"Identical notes are skipped. If a note has changed, both versions are kept for review.\n\n"+
			"Moving from another app? Copy a conversion prompt for your agent.")
	copyPrompt := widget.NewButton("Copy prompt", nil)
	copyPrompt.OnTapped = func() {
		fyne.CurrentApp().Clipboard().SetContent(notebook.ImportPrompt)
		copyPrompt.SetText("Copied")
	}
	choose := widget.NewButton("Choose file", func() {
		d.Hide()
		picker := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, ui.w)
			} else if file != nil {
				ui.importNotes(file)
			}
		}, ui.w)
		picker.SetFilter(storage.NewExtensionFileFilter([]string{".zip"}))
		picker.SetTitleText("Choose a Dense Notes plaintext ZIP")
		picker.SetConfirmText("Import")
		picker.Show()
	})
	choose.Importance = widget.HighImportance
	d.actions(copyPrompt, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), choose)
	d.Show()
}

func (ui *notesWindow) importNotes(file fyne.URIReadCloser) {
	button := ui.importButton
	button.Disable()
	button.SetText("Importing…")
	ui.doc.background(func() {
		result, err := importZIP(ui.book, file, zipProgress(button, "Importing"))
		fyne.Do(func() {
			button.SetText(importLabel)
			button.Enable()
			ui.poll()
			if err != nil {
				dialog.ShowError(fmt.Errorf("import failed: %w", err), ui.w)
				return
			}
			summary := result.String()
			if result.Conflicts > 0 {
				summary += "\n\nOpen a note marked Conflict and choose Resolve conflict to compare versions."
			}
			d := ui.importPanel("Import complete", summary)
			d.actions(layout.NewSpacer(), widget.NewButton("OK", d.Hide))
			d.Show()
		})
	})
}

// Fyne's local reader embeds the open file. Use that same handle throughout
// validation and import, without reopening the path or copying the ZIP.
func importZIP(book *notebook.Book, file fyne.URIReadCloser, progress func(int, int)) (notebook.ImportResult, error) {
	defer file.Close()
	src, ok := file.(interface {
		io.ReaderAt
		Stat() (os.FileInfo, error)
	})
	if !ok {
		return notebook.ImportResult{}, errors.New("choose a ZIP from a local file")
	}
	info, err := src.Stat()
	if err != nil {
		return notebook.ImportResult{}, err
	}
	if !info.Mode().IsRegular() {
		return notebook.ImportResult{}, errors.New("choose a ZIP file")
	}
	return book.ImportPlaintext(src, info.Size(), progress)
}
