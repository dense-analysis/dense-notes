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

func TestWheelOverTable(t *testing.T) {
	ui, _ := testWindow(t)
	ui.w.Resize(fyne.NewSize(960, 520))
	ui.create()
	ui.focusBody()
	d := ui.doc
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	for _, width := range []struct {
		name      string
		columns   int
		overflows bool
	}{{"narrow", 2, false}, {"wide", 12, true}} {
		row := func(first string) string {
			return "| " + first + " |" + strings.Repeat(" Cell |", width.columns-1) + "\n"
		}
		table := row("Heading") + "|" + strings.Repeat(" --- |", width.columns) + "\n" +
			row("Target") + row("Edit") + strings.Repeat(row("Other"), 4)
		text := table + "\n" + strings.Repeat("Below the table.\n\n", 18)
		for _, mode := range []string{"inactive", "active", "entry"} {
			t.Run(width.name+"/"+mode, func(t *testing.T) {
				d.store(text)
				if mode == "inactive" {
					d.place(len(text), true)
				} else {
					d.enterCell(0, 2, 0, 0)
				}
				d.scroll.ScrollToTop()
				var target fyne.CanvasObject
				for _, o := range test.LaidOutObjects(d.column.Objects[0]) {
					if cell, ok := o.(*richBlock); ok && len(cell.runs) > 0 && cell.runs[0].Text == "Target" {
						target = cell
						break
					}
				}
				if target == nil {
					t.Fatal("missing rendered table cell")
				}
				over := target
				if mode == "entry" {
					if d.cell == nil || ui.body.Text != "Edit" {
						t.Fatal("missing active table entry")
					}
					over = ui.body
				}
				// Use real hit testing with the pointer stationary as the
				// page moves across rows. Vertical wheel events must never
				// get converted into sideways table movement.
				pointer := position(over).AddXY(34, 12)
				start := position(target)
				for _, dy := range []float32{-16, -16, 16, 16} {
					previous := d.scroll.Offset.Y
					test.Scroll(ui.w.Canvas(), pointer, 0, dy)
					if d.scroll.Offset.Y != previous-dy || position(target).X != start.X {
						t.Fatalf("vertical wheel %g over %v moved note %g to %g, table x %g to %g",
							dy, pointer, previous, d.scroll.Offset.Y, start.X, position(target).X)
					}
				}
				// A diagonal trackpad gesture should move each axis independently.
				for _, dy := range []float32{0, -12} {
					test.Scroll(ui.w.Canvas(), pointer, -20, dy)
					if moved := position(target).X < start.X; moved != width.overflows || d.scroll.Offset.Y != -dy {
						t.Fatalf("wheel (-20, %g) moved cell from %v to %v, page offset %v",
							dy, start, position(target), d.scroll.Offset)
					}
					test.Scroll(ui.w.Canvas(), pointer, 20, -dy)
				}
				if position(target) != start || ui.selected.Text != text {
					t.Fatal("scrolling did not return to the start or modified the note")
				}
				test.TapCanvas(ui.w.Canvas(), start.AddXY(34, 12))
				if d.cell == nil || ui.body.Text != "Target" {
					t.Fatal("wheel handling blocked tapping a table cell")
				}
			})
		}
	}
}
