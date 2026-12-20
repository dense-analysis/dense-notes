package main

import (
	"strings"
	"testing"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func tapTool(t *testing.T, ui *notesWindow, name string) {
	t.Helper()
	for _, obj := range test.LaidOutObjects(ui.editor) {
		if b, ok := obj.(*widget.Button); ok && b.Text == name {
			test.Tap(b)
			return
		}
	}
	t.Fatalf("missing %q button", name)
}

func TestChecklistEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	key := func(name fyne.KeyName) { ui.body.TypedKey(&fyne.KeyEvent{Name: name}) }
	labels := func(label string, states ...bool) {
		t.Helper()
		if ui.w.Canvas().Focused() != ui.body || ui.body.Text != label {
			t.Fatalf("label %q, focus %T", ui.body.Text, ui.w.Canvas().Focused())
		}
		i := 0
		for _, o := range test.LaidOutObjects(ui.doc.column) {
			if c, ok := o.(*widget.Check); ok {
				if i >= len(states) || states[i] != c.Checked {
					t.Fatalf("unexpected checkbox %d", i)
				}
				i++
			}
		}
		if i != len(states) {
			t.Fatalf("found %d checkboxes, want %d", i, len(states))
		}
	}
	tapTool(t, ui, "Checklist")
	labels("", false)
	test.Type(ui.body, "Tea 🍵")
	for _, o := range test.LaidOutObjects(ui.doc.column) {
		if c, ok := o.(*widget.Check); ok {
			test.Tap(c)
		}
	}
	key(fyne.KeyReturn)
	labels("", true, false)
	if ui.selected.Text != "- [x] Tea 🍵\n- [ ] " {
		t.Fatal(ui.selected.Text)
	}
	test.Type(ui.body, "Biscuits")
	ui.body.setCursor(3)
	key(fyne.KeyReturn)
	labels("cuits", true, false, false)
	if ui.body.byteOffset() != 0 {
		t.Fatal("cursor not at the new label's start")
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	labels("Biscuits", true, false)
	ui.body.TypedShortcut(&fyne.ShortcutRedo{})
	labels("cuits", true, false, false)
	key(fyne.KeyEnd)
	key(fyne.KeyReturn)
	key(fyne.KeyReturn)
	labels("", true, false, false)
	test.Type(ui.body, "Done")
	if !strings.HasSuffix(ui.selected.Text, "- [ ] cuits\n\nDone") {
		t.Fatal(ui.selected.Text)
	}
	ui.toggleSource()
	ui.body.SetText("- [x] complete")
	ui.body.setCursor(len(ui.body.Text))
	key(fyne.KeyEnter)
	if ui.body.Text != "- [x] complete\n- [ ] " {
		t.Fatal("Markdown list continuation failed", ui.body.Text)
	}
}

func TestFormattingSelection(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	test.Type(ui.body, "Tea 🍵")
	ui.body.TypedShortcut(&fyne.ShortcutSelectAll{})
	ui.body.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyB, Modifier: fyne.KeyModifierShortcutDefault})
	if ui.selected.Text != "**Tea 🍵**" || ui.body.SelectedText() != "Tea 🍵" {
		t.Fatalf("lost formatted selection %q in %q", ui.body.SelectedText(), ui.selected.Text)
	}
	ui.body.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyB, Modifier: fyne.KeyModifierShortcutDefault})
	if ui.selected.Text != "Tea 🍵" {
		t.Fatal(ui.selected.Text)
	}
	tapTool(t, ui, "Checklist")
	if ui.body.Text != "Tea 🍵" || ui.selected.Text != "- [ ] Tea 🍵" {
		t.Fatal(ui.selected.Text)
	}
}

func TestParagraphAfterTableOrList(t *testing.T) {
	ui, _ := testWindow(t)
	for _, source := range []string{"| Item |\n| --- |\n| Tea |\n", "- [x] Done\n", "- Item\n"} {
		ui.create()
		ui.focusBody()
		ui.body.SetText(source)
		ui.doc.edit(0)
		ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
		if ui.selected.Text != source {
			t.Fatal("leaving a block changed the note")
		}
		test.Type(ui.body, "After")
		if ui.selected.Text != source+"\nAfter" || len(markdown.Parse(ui.selected.Text)) != 2 {
			t.Fatalf("lost the next paragraph in %q", ui.selected.Text)
		}
	}
}

func TestTableEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.w.Resize(fyne.NewSize(808, 480))
	ui.create()
	key := func(name fyne.KeyName) { ui.body.TypedKey(&fyne.KeyEvent{Name: name}) }
	cell := func(row, col int, value string) {
		t.Helper()
		c := ui.doc.cell
		if c == nil || c.row != row || c.col != col || ui.body.Text != value ||
			ui.w.Canvas().Focused() != ui.body || !ui.doc.cellBar.Visible() {
			t.Fatalf("expected cell %d,%d %q, got %+v %q", row, col, value, c, ui.body.Text)
		}
	}
	tapTool(t, ui, "Table")
	cell(0, 0, "")
	grid := ui.doc.cell.scroll
	test.Type(ui.body, "Item")
	if ui.doc.cell.scroll != grid {
		t.Fatal("typing rebuilt the grid")
	}
	key(fyne.KeyTab)
	test.Type(ui.body, "Cost")
	key(fyne.KeyEnter)
	cell(1, 1, "")
	shift := &fyne.KeyEvent{Name: desktop.KeyShiftLeft}
	ui.body.KeyDown(shift)
	key(fyne.KeyTab)
	ui.body.KeyUp(shift)
	cell(1, 0, "")
	test.Type(ui.body, "Tea | 茶")
	key(fyne.KeyTab)
	test.Type(ui.body, "4")
	key(fyne.KeyTab)
	cell(2, 0, "")
	if !strings.Contains(ui.selected.Text, "Tea \\| 茶") {
		t.Fatal(ui.selected.Text)
	}
	tapTool(t, ui, "Column")
	cell(2, 1, "")
	test.Type(ui.body, "Cup")
	tapTool(t, ui, "Row")
	cell(3, 1, "")
	ui.doc.editTable("removeRow")
	cell(2, 1, "Cup")
	before := ui.selected.Text
	ui.doc.editTable("removeColumn")
	cell(2, 1, "")
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != before {
		t.Fatal("undo did not recover the populated column")
	}
	ui.body.TypedShortcut(&fyne.ShortcutRedo{})
	if t1 := markdown.ReadTable(ui.selected.Text); t1 == nil || len(t1.Align) != 2 {
		t.Fatal(ui.selected.Text)
	}
	tapTool(t, ui, "Done")
	if ui.doc.cell != nil || !ui.doc.formatBar.Visible() {
		t.Fatal("did not leave table mode")
	}
	test.Type(ui.body, "After")
	if !strings.HasSuffix(ui.selected.Text, "\n\nAfter") || len(markdown.Parse(ui.selected.Text)) != 2 {
		t.Fatal("next paragraph became a table row", ui.selected.Text)
	}
}
