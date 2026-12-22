package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestDesktopActionSpacing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	canvas := ui.w.Canvas()
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	gap := func(left, right fyne.CanvasObject) {
		t.Helper()
		if n := position(right).X - position(left).X - left.Size().Width; n < 8 {
			t.Errorf("%T and %T separated by %g at %v", left, right, n, canvas.Size())
		}
	}
	checkBar := func(bar *fyne.Container) {
		t.Helper()
		var last fyne.CanvasObject
		for _, obj := range bar.Objects {
			if obj.Visible() {
				if last != nil {
					gap(last, obj)
				}
				last = obj
			}
		}
		if last == nil || position(last).X+last.Size().Width > canvas.Size().Width-12 {
			t.Errorf("toolbar exceeds the editor margin at %v", canvas.Size())
		} else {
			gap(last, ui.undoButton)
		}
		gap(ui.undoButton, ui.redoButton)
	}
	for _, size := range []fyne.Size{fyne.NewSize(1180, 760), fyne.NewSize(808, 510)} {
		ui.w.Resize(size)
		if min := canvas.Content().MinSize(); min.Width > size.Width || min.Height > size.Height {
			t.Errorf("panes need %v at %v", min, size)
		}
		gap(ui.title, ui.modeButton)
		gap(ui.modeButton, ui.pin)
		gap(ui.pin, ui.more)
		if position(ui.more).Y < 12 || position(ui.more).X+ui.more.Size().Width > canvas.Size().Width-12 {
			t.Errorf("menu against window edge at %v", size)
		}
		checkBar(ui.doc.formatBar)
		if n := position(ui.doc.formatBar).Y - position(ui.tags).Y - ui.tags.Size().Height; n < 8 {
			t.Errorf("toolbar %g below tags", n)
		}
		tapTool(t, ui, "Table")
		checkBar(ui.doc.cellBar)
		ui.doc.leaveTable()
		tapTool(t, ui, "Checklist")
		checkBar(ui.doc.listBar)
		ui.doc.finishBlock()
	}
	ui.settings()
	var cancel, save *widget.Button
	for _, obj := range test.LaidOutObjects(canvas.Overlays().Top()) {
		if b, ok := obj.(*widget.Button); ok {
			switch b.Text {
			case "Cancel":
				cancel = b
			case "Save settings":
				save = b
			}
		}
	}
	if cancel == nil || save == nil {
		t.Fatal("missing settings actions")
	}
	gap(cancel, save)
	if position(save).Y+save.Size().Height > canvas.Size().Height-12 {
		t.Fatal("save button clipped on small windows")
	}
}
