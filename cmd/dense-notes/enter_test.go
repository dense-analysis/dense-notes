package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestEnterEmptyFirstListItem(t *testing.T) {
	ui := selectionWindow(t, "")
	d, e := ui.doc, ui.body
	for _, tc := range []struct{ first, next, markers string }{
		{"-", "- ", "••"},
		{"*", "* ", "••"},
		{"+", "+ ", "••"},
		{"1.", "2. ", "1.2."},
		{"- ", "- ", "••"},
		{"* ", "* ", "••"},
		{"1. ", "2. ", "1.2."},
		{"3) ", "4) ", "3)4)"},
		{"- [ ] ", "- [ ] ", "□□"},
		{"- [x] ", "- [ ] ", "☑□"},
	} {
		t.Run(tc.first, func(t *testing.T) {
			d.store("")
			d.place(0, false)
			if tc.first == "- [ ] " {
				tapTool(t, ui, "Checklist")
			} else {
				test.Type(e, tc.first)
			}
			e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
			want := tc.first + "\n" + tc.next
			if ui.selected.Text != want || d.cursor() != len(want) || e.Text != "" ||
				d.marker == nil || !d.listBar.Visible() || ui.w.Canvas().Focused() != e {
				t.Fatalf("Enter gave %q at %d, visible label %q", ui.selected.Text, d.cursor(), e.Text)
			}
			var markers string
			for _, obj := range test.LaidOutObjects(d.column) {
				switch v := obj.(type) {
				case *widget.Label:
					markers += v.Text
				case *widget.Check:
					if v.Checked {
						markers += "☑"
					} else {
						markers += "□"
					}
				}
			}
			if markers != tc.markers {
				t.Fatalf("visible markers %q, want %q", markers, tc.markers)
			}
			e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnter})
			if ui.selected.Text != tc.first+"\n\n" || d.listBar.Visible() {
				t.Fatalf("second Enter did not leave the list in %q", ui.selected.Text)
			}
			e.TypedRune('!')
			if ui.selected.Text != tc.first+"\n\n!" {
				t.Fatal("typing after the list changed the first item", ui.selected.Text)
			}
		})
	}
}

func TestEditBareFirstItem(t *testing.T) {
	ui := selectionWindow(t, "")
	d, e := ui.doc, ui.body
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	for _, row := range []struct{ first, next string }{
		{"-", "- "}, {"1.", "2. "}, {"- [x]", "- [ ] "},
	} {
		d.store(row.first)
		d.place(len(row.first), false)
		e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnter})
		if ui.selected.Text != row.first+"\n"+row.next || d.rendered[0].view == nil {
			t.Fatalf("Enter on bare %q left %q", row.first, ui.selected.Text)
		}
		first := d.rendered[0].view
		x := float32(10) // Tap the bullet or number itself.
		if d.rendered[0].block.Kind == "task" {
			x = first.Size().Width / 2 // Leave the check state alone.
		}
		test.TapCanvas(ui.w.Canvas(), position(first).AddXY(x, first.Size().Height/2))
		e.TypedRune('🍵')
		if ui.selected.Text != row.first+" 🍵\n"+row.next || d.cursor() != len(row.first+" 🍵") {
			t.Fatalf("typed into %q, got %q at %d", row.first, ui.selected.Text, d.cursor())
		}
	}
}

func TestEnterEmptyListInSource(t *testing.T) {
	ui := selectionWindow(t, "")
	ui.toggleSource()
	for _, first := range []string{"- ", "1. ", "- [ ] "} {
		test.Type(ui.body, first)
		ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnter})
		if ui.selected.Text != "" || ui.body.Text != "" {
			t.Fatalf("Enter on empty %q in source left %q", first, ui.selected.Text)
		}
	}
}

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

func TestMoveBetweenFormattedLines(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	for _, tc := range []struct {
		before, after string
		key           fyne.KeyName
	}{
		{"fi¦rst\n- [x] hello", "first\n- [x] he¦llo", fyne.KeyDown},
		{"## Hé¦llo\n**Second**", "## Héllo\n**Se¦cond**", fyne.KeyDown},
		{"**First**\n## Se¦cond", "**Fi¦rst**\n## Second", fyne.KeyUp},
		{"## First¦\n中\nThen", "## First\n中¦\nThen", fyne.KeyDown},
		{"first\n**se¦cond**\nthird", "first\n**second**\nth¦ird", fyne.KeyDown},
		{"- [x] first¦\n- [ ] second", "- [x] first\n- [ ] ¦second", fyne.KeyRight},
		{"- [x] first\n- [ ] ¦second", "- [x] first¦\n- [ ] second", fyne.KeyLeft},
		{"first\n¦\nnext", "first¦\nnext", fyne.KeyBackspace},
		{"first\n¦\nnext", "first\n¦next", fyne.KeyDelete},
	} {
		pre, post, _ := strings.Cut(tc.before, "¦")
		d.store(pre + post)
		d.place(len(pre), false)
		e.TypedKey(&fyne.KeyEvent{Name: tc.key})
		e.TypedRune('!')
		if want := strings.Replace(tc.after, "¦", "!", 1); ui.selected.Text != want {
			t.Errorf("%q + %s then typing got %q, want %q", tc.before, tc.key, ui.selected.Text, want)
		}
	}
}

func TestMoveThroughWrappedHeading(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	heading := "# " + strings.Repeat("one two three ", 15) + "four"
	d.store(heading + "\n- [ ] Next")
	d.place(len("# on"), false)
	// A single bold run, split once per visual line by the heading font.
	var rows []glyphRun
	for _, run := range e.live.pieces {
		if run.start != run.end {
			rows = append(rows, run)
		}
	}
	if len(rows) < 3 {
		t.Fatal("expected a wrapped heading")
	}
	press := func(key fyne.KeyName, want int) {
		t.Helper()
		e.TypedKey(&fyne.KeyEvent{Name: key})
		if d.cursor() != want {
			t.Fatalf("%s moved to %d, want %d", key, d.cursor(), want)
		}
	}
	for _, row := range rows[1:] {
		press(fyne.KeyDown, len("# on")+row.start)
	}
	press(fyne.KeyDown, len(heading+"\n- [ ] Ne"))
	for i := len(rows) - 1; i > 0; i-- {
		press(fyne.KeyUp, len("# on")+rows[i].start)
	}
	press(fyne.KeyHome, len("# ")+rows[1].start)
	press(fyne.KeyEnd, len("# ")+rows[1].end)
}

func TestEnterAndRejoinFormattedWord(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	for _, source := range []string{"**héllo**", "_héllo_", "~~héllo~~", "`héllo`", "**_héllo_**", "# **héllo**"} {
		pos := strings.Index(source, "l")
		for _, key := range []fyne.KeyName{fyne.KeyBackspace, fyne.KeyDelete} {
			d.store(source)
			d.place(pos, false)
			e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
			if key == fyne.KeyDelete {
				e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
			}
			e.TypedKey(&fyne.KeyEvent{Name: key})
			if ui.selected.Text != source || d.cursor() != pos || e.Text != "héllo" {
				t.Errorf("Enter then %s in %q gave %q at %d (%q)", key, source, ui.selected.Text, d.cursor(), e.Text)
			}
		}
	}
}
