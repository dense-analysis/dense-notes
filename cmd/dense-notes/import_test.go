package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestPlaintextImportPrompt(t *testing.T) {
	ui, _ := testWindow(t)
	c := ui.w.Canvas()
	for _, size := range []fyne.Size{fyne.NewSize(1180, 760), fyne.NewSize(808, 510)} {
		ui.w.Resize(size)
		ui.settings()
		settings := c.Overlays().Top()
		left, right := ui.importButton, ui.exportButton
		if !slices.Contains(test.LaidOutObjects(settings), fyne.CanvasObject(left)) ||
			left.Text != "Import ZIP" || left.Icon == nil || left.Disabled() {
			t.Fatal("missing import action in Settings")
		}
		if left.Position().Y == right.Position().Y && right.Position().X-left.Position().X-left.Size().Width < buttonGap {
			t.Fatal("ZIP controls too close together")
		}
		test.Tap(ui.importButton)
		var warning bool
		var choose *widget.Button
		for _, obj := range test.LaidOutObjects(c.Overlays().Top()) {
			switch v := obj.(type) {
			case *widget.Label:
				if strings.Contains(v.Text, "plaintext ZIP") && strings.Contains(v.Text, "both versions") &&
					strings.Contains(v.Text, "sync if Git is configured") {
					warning = true
				}
			case *widget.Button:
				if v.Text == "Choose file" {
					choose = v
				}
			}
		}
		if !warning || choose == nil {
			t.Fatal("missing import guidance")
		}
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(choose)
		if pos.X+choose.Size().Width > size.Width-20 || pos.Y+choose.Size().Height > size.Height-16 {
			t.Fatal("import action clipped", size)
		}
		tapViewerButton(t, ui, "Copy prompt")
		if copied := fyne.CurrentApp().Clipboard().Content(); copied != notebook.ImportPrompt ||
			!strings.Contains(copied, "notes/<id>.md") {
			t.Fatal("missing conversion instructions")
		}
		tapViewerButton(t, ui, "Cancel")
		if ui.importButton.Disabled() || c.Overlays().Top() != settings {
			t.Fatal("cancel did not return to Settings")
		}
		c.OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	}
}

func TestDesktopImportKeepsEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.body.SetText("Original")
	original := ui.selected
	path, err := exportZIP(ui.book, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	file, err := storage.Reader(storage.NewFileURI(path))
	if err != nil {
		t.Fatal(err)
	}
	// Pause the worker to edit the note and revisit Settings during import.
	var worker func()
	ui.doc.background = func(f func()) { worker = f }
	ui.importNotes(file)
	ui.body.SetText("My newer draft")
	ui.settings()
	if worker == nil || !ui.importButton.Disabled() || !strings.Contains(ui.importButton.Text, "Importing") {
		t.Fatal("import should run once across Settings visits")
	}
	worker()
	if _, err := file.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Fatal("import left the ZIP open", err)
	}
	if ui.importButton.Disabled() || ui.importButton.Text != importLabel {
		t.Fatal("import action was not restored")
	}
	if !slices.ContainsFunc(test.LaidOutObjects(ui.w.Canvas().Overlays().Top()), func(obj fyne.CanvasObject) bool {
		label, ok := obj.(*widget.Label)
		return ok && strings.Contains(label.Text, "Resolve conflict")
	}) {
		t.Fatal("summary should explain how to compare the two versions")
	}
	tapViewerButton(t, ui, "OK")
	ui.w.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if len(ui.notes) != 2 || !ui.selected.HasConflict || !ui.resolve.Visible() {
		t.Fatal("imported versions missing after leaving Settings")
	}
	if ui.selected.ID != original.ID || ui.selected.Text != "My newer draft" || ui.undoButton.Disabled() {
		t.Fatal("import disturbed the active draft or undo history")
	}
}

func TestDesktopImportError(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	path := filepath.Join(t.TempDir(), "broken.zip")
	if err := os.WriteFile(path, []byte("invalid ZIP"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := storage.Reader(storage.NewFileURI(path))
	if err != nil {
		t.Fatal(err)
	}
	ui.importNotes(file)
	if ui.importButton.Disabled() || ui.importButton.Text != importLabel || len(ui.notes) != 0 {
		t.Fatal("failed import should allow retry")
	}
	for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		if l, ok := obj.(*widget.Label); ok && strings.Contains(l.Text, "Import failed") {
			return
		}
	}
	t.Fatal("missing ZIP import error")
}
