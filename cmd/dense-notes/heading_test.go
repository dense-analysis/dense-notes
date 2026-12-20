package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
)

func TestRetypeHeadingLevels(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	const before, title, after = "Above\n  ", "**Café** 🍵", "\nBelow"
	d.store(before + "###\t" + title + after)
	d.place(len(before+"###\t"), false)
	check := func(level int) {
		t.Helper()
		prefix := before + strings.Repeat("#", level) + "\t"
		if ui.selected.Text != prefix+title+after || d.marker == nil || d.marker.Level != level ||
			e.Text != "Café 🍵" || d.cursor() != len(prefix) || e.byteOffset() != 0 || ui.w.Canvas().Focused() != e {
			t.Fatalf("H%d got %q at %d, visible %q at %d", level, ui.selected.Text, d.cursor(), e.Text, e.byteOffset())
		}
	}
	shift := &fyne.KeyEvent{Name: desktop.KeyShiftLeft}
	e.KeyDown(shift)
	for level := 1; level <= 7; level++ {
		// A desktop layout can send a physical key before every rune.
		e.TypedKey(&fyne.KeyEvent{Name: fyne.Key3})
		e.TypedRune('#')
		check(min(level, 6))
	}
	e.KeyUp(shift)
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeySpace})
	e.TypedRune(' ')
	check(6)
	e.TypedShortcut(&fyne.ShortcutUndo{})
	check(3)
	e.TypedShortcut(&fyne.ShortcutRedo{})
	check(6)
	test.Type(e, "## New ")
	if ui.selected.Text != before+"##\tNew "+title+after {
		t.Fatalf("typing before the title changed it to %q", ui.selected.Text)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnd})
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if ui.selected.Text != before+"##\tNew "+title+"\n"+after {
		t.Fatalf("Enter after heading gave %q", ui.selected.Text)
	}
}

func TestRetypeHeadingSequenceEnds(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	d.store("### Title")
	d.place(len("### "), false)
	test.Type(e, "###")
	if len(d.undoStack) != 0 || ui.selected.Text != "### Title" {
		t.Fatalf("returning to same level added an undo step: %+v", d.undoStack)
	}
	for _, reset := range []func(){
		func() { e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyHome}) },
		func() {
			e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
			e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
		},
		func() { e.FocusLost(); e.FocusGained() },
		func() { e.TypedRune(' ') },
	} {
		reset()
		e.TypedRune('#')
		if ui.selected.Text != "# Title" || e.byteOffset() != 0 {
			t.Fatalf("stale heading sequence: %q", ui.selected.Text)
		}
		e.TypedRune('#')
	}
}

func TestRetypeHeadingScope(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	for _, marked := range []string{"## Na¦me", "- [ ] ¦task", "- ¦item", "```go\n¦code\n```", "| A |\n| --- |\n| ¦value |"} {
		left, right, _ := strings.Cut(marked, "¦")
		d.store(left + right)
		d.place(len(left), false)
		e.TypedRune('#')
		if ui.selected.Text != left+"#"+right {
			t.Errorf("typed hash in %q gave %q", marked, ui.selected.Text)
		}
	}
	d.store("## Name")
	d.place(3, false)
	e.selectBytes(0, 3)
	e.TypedRune('#')
	if ui.selected.Text != "## #e" {
		t.Fatal("hash did not replace selection", ui.selected.Text)
	}
	d.store("## Name")
	d.place(3, false)
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent("### ")
	e.paste(clip, "")
	if ui.selected.Text != "## ### Name" {
		t.Fatal("paste changed the heading", ui.selected.Text)
	}
	ui.toggleSource()
	d.place(0, false)
	e.TypedRune('#')
	if ui.selected.Text != "### ### Name" {
		t.Fatal("source mode intercepted hash", ui.selected.Text)
	}
}
