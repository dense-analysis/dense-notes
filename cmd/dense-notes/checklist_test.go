package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// Inspect the current renderer. Recreating it after a tap could hide
// stale styles in either the active editor or the cached task label.
func taskAppearance(t *testing.T, d *document) (*widget.Check, map[string]fyne.TextStyle) {
	t.Helper()
	var box *widget.Check
	styles := make(map[string]fyne.TextStyle)
	var inspect func(fyne.CanvasObject)
	inspect = func(obj fyne.CanvasObject) {
		var children []fyne.CanvasObject
		switch o := obj.(type) {
		case *widget.Check:
			box = o
		case *canvas.Text:
			styles[strings.TrimSpace(o.Text)] = o.TextStyle
		case *fyne.Container:
			children = o.Objects
		case fyne.Widget:
			children = test.WidgetRenderer(o).Objects()
		}
		for _, child := range children {
			inspect(child)
		}
	}
	inspect(d.column)
	if box == nil {
		t.Fatal("missing task checkbox")
	}
	return box, styles
}

func TestTaskStrikePreservesMarkdown(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	const label = "plain **bold** _italic_ `code` ~~old~~"
	d.store("- [x] " + label)
	check := func(checked bool) *widget.Check {
		t.Helper()
		box, styles := taskAppearance(t, d)
		want := "- [ ] " + label
		if checked {
			want = "- [x] " + label
		}
		if ui.selected.Text != want || box.Checked != checked {
			t.Fatalf("checkbox %t, got %q, want %q", box.Checked, ui.selected.Text, want)
		}
		for _, text := range []string{"plain", "bold", "italic", "code", "old"} {
			if style, ok := styles[text]; !ok || style.Strikethrough != (checked || text == "old") {
				t.Fatalf("checked=%t, missing or incorrect strike on %q in %+v", checked, text, styles)
			}
		}
		if !styles["bold"].Bold || !styles["italic"].Italic || !styles["code"].Monospace {
			t.Fatalf("lost nested styles: %+v", styles)
		}
		return box
	}
	for _, tail := range []bool{true, false} {
		d.place(len(ui.selected.Text), tail)
		pos := d.cursor()
		test.Tap(check(true))
		test.Tap(check(false))
		check(true)
		if pos != d.cursor() || ui.w.Canvas().Focused() != e {
			t.Fatal("toggling a task moved the caret or lost focus")
		}
	}
	e.TypedShortcut(&fyne.ShortcutUndo{})
	check(false)
	e.TypedShortcut(&fyne.ShortcutRedo{})
	check(true)
	ui.toggleSource()
	if e.Text != "- [x] "+label || e.live.active() {
		t.Fatalf("source mode drew task styles or rewrote the label: %q", e.Text)
	}
}

func TestPlainTaskStrikeWhileEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	tapTool(t, ui, "Checklist")
	e := ui.body
	test.Type(e, "Tea")
	box, _ := taskAppearance(t, ui.doc)
	test.Tap(box)
	e.TypedRune('!')
	if !e.live.active() || !e.live.pieces[0].text.TextStyle.Strikethrough {
		t.Fatal("checked plain label was not struck through while typing")
	}
	test.Tap(box)
	if e.live.active() || ui.selected.Text != "- [ ] Tea!" {
		t.Fatal("unchecking kept the task style or added Markdown", ui.selected.Text)
	}
	test.Tap(box)
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	test.Type(e, "Cake")
	if e.live.active() || ui.selected.Text != "- [x] Tea!\n- [ ] Cake" {
		t.Fatal("next task inherited the checked style", ui.selected.Text)
	}
}
