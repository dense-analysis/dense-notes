package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestEnterBetweenExistingLines(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e, d := ui.body, ui.doc
	for _, tc := range []struct{ before, after string }{
		{"First¦\nNext", "First\n¦\nNext"},
		{"First\n¦Next", "First\n\n¦Next"},
		{"¦First\nNext", "\n¦First\nNext"},
		{"First¦\n\nNext", "First\n¦\n\nNext"},
		{"First¦\n## Heading", "First\n¦\n## Heading"},
		{"First¦\n- [ ] Task", "First\n¦\n- [ ] Task"},
		{"First¦\n\n| Table |\n| --- |\n| Next |", "First\n¦\n\n| Table |\n| --- |\n| Next |"},
		{"_First_¦\n**Next**", "_First_\n¦\n**Next**"},
		{"**Früh¦ling**\nNext", "**Früh**\n¦**ling**\nNext"},
		{"_äpp¦le_\n## Next", "_äpp_\n¦_le_\n## Next"},
		{"first **🌱**\nsecond¦\nthird", "first **🌱**\nsecond\n¦\nthird"},
	} {
		t.Run(tc.before, func(t *testing.T) {
			pre, post, _ := strings.Cut(tc.before, "¦")
			d.store(pre + post)
			d.place(len(pre), false)
			before, after, _ := strings.Cut(tc.after, "¦")
			var previousY float32
			for i, key := range []fyne.KeyName{fyne.KeyReturn, fyne.KeyEnter, fyne.KeyReturn, fyne.KeyReturn} {
				e.TypedKey(&fyne.KeyEvent{Name: key})
				if ui.selected.Text != before+after || d.cursor() != len(before) || ui.w.Canvas().Focused() != e {
					t.Fatalf("enter %d: %q, caret %d, want %q at %d", i+1, ui.selected.Text, d.cursor(), before+after, len(before))
				}
				y := d.active.Position().Y + e.CursorPosition().Y
				if i > 0 && y <= previousY+5 {
					t.Fatalf("enter %d left the new line invisible: y=%g, before=%g, source=%q", i+1, y, previousY, ui.selected.Text)
				}
				previousY = y
				if i < 3 {
					before += "\n"
				}
			}
			test.Type(e, "! ")
			if ui.selected.Text != before+"! "+after {
				t.Fatalf("moved insertion: %q", ui.selected.Text)
			}
		})
	}
}

func TestEnterSelectionUndoAndSource(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e, d := ui.body, ui.doc
	for _, source := range []bool{false, true} {
		if d.source != source {
			ui.toggleSource()
		}
		text := "Keep this and that\nNext"
		d.store(text)
		d.place(0, false)
		e.selectBytes(len("Keep this"), len("Keep this and "))
		e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnter})
		if ui.selected.Text != "Keep this\nthat\nNext" || d.cursor() != len("Keep this\n") {
			t.Fatalf("source=%t: Enter replaced selection with %q, caret %d", source, ui.selected.Text, d.cursor())
		}
		e.TypedShortcut(&fyne.ShortcutUndo{})
		if ui.selected.Text != text {
			t.Fatalf("source=%t: failed to undo Enter: %q", source, ui.selected.Text)
		}
		e.TypedShortcut(&fyne.ShortcutRedo{})
		if ui.selected.Text != "Keep this\nthat\nNext" {
			t.Fatalf("source=%t: failed to redo Enter: %q", source, ui.selected.Text)
		}
	}
}

func TestClickMiddleBlankLine(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d := ui.doc
	const text = "first\n\n\n\n**following**"
	d.store(text)
	d.place(0, false)
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	space := d.column.Objects[1]
	test.TapCanvas(ui.w.Canvas(), position(space).AddXY(22, space.Size().Height/2))
	ui.body.TypedRune('🍎')
	if ui.selected.Text != "first\n\n🍎\n\n**following**" {
		t.Fatalf("tap on second blank line typed in wrong position: %q", ui.selected.Text)
	}
}

func TestWindowsLineEndings(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	const original = "**First**\r\n_Second_"
	incoming := ui.selected
	incoming.Text = original
	saved, err := ui.book.Save(incoming)
	if err != nil {
		t.Fatal(err)
	}
	ui.refresh(false)
	ui.focusBody()
	d, e := ui.doc, ui.body
	d.place(0, false)
	if n := ui.book.List("All notes", "First")[0]; n.Text != original || n.Revision != saved.Revision {
		t.Fatal("merely displaying a CRLF note rewrote it")
	}
	for _, key := range []fyne.KeyName{fyne.KeyEnd, fyne.KeyReturn, fyne.KeyEnter} {
		e.TypedKey(&fyne.KeyEvent{Name: key})
	}
	test.Type(e, "Middle")
	if ui.selected.Text != "**First**\n\nMiddle\n_Second_" || ui.selected.ID != saved.ID || ui.selected.HasConflict {
		t.Fatalf("split line ending or false conflict: %+v", ui.selected)
	}

	ui.create()
	ui.focusBody()
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent(original)
	e.paste(clip, "")
	if ui.selected.Text != "**First**\n_Second_" {
		t.Fatalf("paste kept a split line ending: %q", ui.selected.Text)
	}
}
