package main

import (
	"errors"
	"fmt"
	"os"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

const importLabel = "Import ZIP"

func (ui *notesWindow) zipPanel(title, text string) *panel {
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
	d := ui.zipPanel("Import notes from a ZIP?",
		"Choose a Dense Notes plaintext ZIP. Anyone with a copy can still read it. "+
			"Imported notes will sync if Git is configured.\n\n"+
			"Identical notes are skipped. If a note has changed, both versions are kept for review.\n\n"+
			"Moving from another app? Copy a conversion prompt for your agent.")
	copyPrompt := widget.NewButton("Copy prompt", nil)
	copyPrompt.OnTapped = func() {
		fyne.CurrentApp().Clipboard().SetContent(notebook.ImportPrompt)
		copyPrompt.SetText("Copied")
	}
	choose := widget.NewButton("Choose file", func() {
		d.Hide()
		ui.choosePath(chooseZIP, ui.importNotes)
	})
	choose.Importance = widget.HighImportance
	d.actions(copyPrompt, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), choose)
	d.Show()
}

func (ui *notesWindow) importNotes(path string) {
	button := ui.importButton
	button.Disable()
	button.SetText("Importing…")
	ui.doc.background(func() {
		result, err := importZIP(ui.book, path, zipProgress(button, "Importing"))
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
			d := ui.zipPanel("Import complete", summary)
			d.actions(layout.NewSpacer(), widget.NewButton("OK", d.Hide))
			d.Show()
		})
	})
}

// Open and validate the selected file on the worker. Use the same handle
// throughout import, without copying the ZIP or loading it into memory.
func importZIP(book *notebook.Book, path string, progress func(int, int)) (notebook.ImportResult, error) {
	info, err := os.Stat(path)
	if err != nil {
		return notebook.ImportResult{}, err
	}
	if !info.Mode().IsRegular() {
		return notebook.ImportResult{}, errors.New("choose a ZIP file")
	}
	file, err := os.Open(path)
	if err != nil {
		return notebook.ImportResult{}, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return notebook.ImportResult{}, err
	}
	if !os.SameFile(info, opened) {
		return notebook.ImportResult{}, errors.New("the selected ZIP changed before it could be opened")
	}
	return book.ImportPlaintext(file, opened.Size(), progress)
}
