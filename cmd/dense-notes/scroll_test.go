package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestScrollRoomBelowCaret(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d := ui.doc
	original := strings.Repeat("Some text in a note.\n\n", 28) + "Last line"
	ui.body.SetText(original)
	assertRoom := func() {
		t.Helper()
		position := fyne.CurrentApp().Driver().AbsolutePositionForObject
		y := position(ui.body).Y - position(d.scroll).Y + ui.body.CursorPosition().Y
		height := d.scroll.Size().Height
		gap := height - (y + 24)
		if y < 0 || gap < min(80, height/6) {
			t.Fatalf("caret at %g in viewport %g leaves %g below the line (offset %g)", y, height, gap, d.scroll.Offset.Y)
		}
	}
	for _, h := range []float32{760, 420} {
		ui.w.Resize(fyne.NewSize(960, h))
		for _, source := range []bool{false, true} {
			if d.source != source {
				ui.toggleSource()
			}
			d.place(len(original), false)
			d.scroll.ScrollToTop()
			d.reveal()
			assertRoom()
			ui.body.TypedRune('!')
			assertRoom()
			ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
			d.scroll.ScrollToBottom()
			assertRoom()
			d.place(0, false)
			d.reveal()
			if d.scroll.Offset.Y > 8 || ui.selected.Text != original {
				t.Fatal("scrolling to the start failed or changed the note", d.scroll.Offset.Y)
			}
			d.scroll.ScrollToBottom()
			position := fyne.CurrentApp().Driver().AbsolutePositionForObject
			test.TapCanvas(ui.w.Canvas(), position(d.scroll).AddXY(40, d.scroll.Size().Height-16))
			if d.cursor() != len(original) || ui.selected.Text != original {
				t.Fatal("clicking the bottom margin should place the caret without inserting text")
			}
			assertRoom()
		}
	}
}
