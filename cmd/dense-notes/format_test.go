package main

import (
	"strings"
	"testing"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func tapTool(t *testing.T, ui *notesWindow, name string) {
	t.Helper()
	type tool interface {
		fyne.Tappable
		fyne.Accessible
	}
	for _, obj := range test.LaidOutObjects(ui.editor) {
		if b, ok := obj.(tool); ok && b.AccessibilityLabel() == name {
			test.Tap(b)
			return
		}
	}
	t.Fatalf("missing %q button", name)
}

func tapTask(t *testing.T, ui *notesWindow, name string) {
	t.Helper()
	tapTool(t, ui, "Tasks")
	menu, ok := ui.w.Canvas().Focused().(*widget.PopUpMenu)
	if !ok {
		t.Fatal("Tasks did not open a menu")
	}
	for _, item := range menu.Items {
		var label string
		var hasIcon bool
		for _, obj := range test.LaidOutObjects(item) {
			switch o := obj.(type) {
			case *canvas.Text:
				label = o.Text
			case *canvas.Image:
				hasIcon = hasIcon || o.Visible() && o.Resource != nil
			}
		}
		if label == name {
			if !hasIcon {
				t.Fatalf("missing icon for %q", name)
			}
			test.Tap(item.(fyne.Tappable))
			return
		}
	}
	t.Fatalf("missing %q in Tasks menu", name)
}

func TestListTools(t *testing.T) {
	for _, markers := range [][2]string{{"- ", "- "}, {"1. ", "2. "}, {"- [ ] ", "- [x] "}} {
		text := markers[0] + "Parent\n" + markers[1] + "Tea 🍵"
		ui := selectionWindow(t, text)
		d := ui.doc
		d.edit(len(text))
		if !d.listBar.Visible() || d.formatBar.Visible() || d.cellBar.Visible() ||
			d.tasks.Visible() != strings.Contains(markers[1], "[x]") {
			t.Fatalf("wrong list tools for %q", text)
		}
		ui.body.selectBytes(len("Tea "), len("Tea 🍵"))
		for i, action := range []string{"Increase indent", "Decrease indent", "Decrease indent"} {
			tapTool(t, ui, action)
			if d.marker == nil || (d.marker.Depth > 0) != (i == 0) ||
				ui.body.SelectedText() != "🍵" || ui.w.Canvas().Focused() != ui.body {
				t.Fatalf("%s lost list level, focus or selection in %q", action, ui.selected.Text)
			}
		}
		if ui.selected.Text != text || len(d.undoStack) != 2 {
			t.Fatalf("indent round trip left %q and %d edits", ui.selected.Text, len(d.undoStack))
		}
		ui.toggleSource()
		if d.listBar.Visible() || !d.formatBar.Visible() {
			t.Fatal("list tools remained visible in source mode")
		}
	}
}

func TestListToolsOnEmptyItems(t *testing.T) {
	ui := selectionWindow(t, "")
	d := ui.doc
	for _, marker := range []string{"- ", "1. "} {
		test.Type(ui.body, marker)
		if !d.listBar.Visible() || d.tasks.Visible() {
			t.Fatalf("wrong tools on empty item %q", marker)
		}
		ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
		if ui.selected.Text != "" || d.listBar.Visible() {
			t.Fatalf("list tools remained after erasing %q", marker)
		}
	}
	tapTool(t, ui, "Checklist")
	if !d.tasks.Visible() {
		t.Fatal("empty task has no Tasks menu")
	}
	box, _ := taskAppearance(t, d)
	test.Tap(box)
	tapTask(t, ui, "Clear checked")
	if ui.selected.Text != "" || d.listBar.Visible() || ui.w.Canvas().Focused() != ui.body {
		t.Fatal("clearing every task did not return to a blank editor")
	}
}

func TestCheckAllHistory(t *testing.T) {
	const (
		other     = "- [ ] Bread\n- [x] Jam\n\n"
		original  = other + "- [ ] Tea\n  - [X] **Milk**\n- [ ] Cake"
		checked   = other + "- [x] Tea\n  - [X] **Milk**\n- [x] Cake"
		unchecked = other + "- [ ] Tea\n  - [ ] **Milk**\n- [ ] Cake"
	)
	ui := selectionWindow(t, original)
	ui.doc.edit(strings.Index(original, "Milk"))
	ui.body.selectBytes(1, 3)
	check := func(want string) {
		t.Helper()
		if ui.selected.Text != want || ui.w.Canvas().Focused() != ui.body {
			t.Fatalf("want %q with editor focus, got %q", want, ui.selected.Text)
		}
		_, styles := taskAppearance(t, ui.doc)
		for _, task := range markdown.Parse(want) {
			label := task.Runs[0].Text
			if style, ok := styles[label]; !ok || style.Strikethrough != task.Checked {
				t.Fatalf("incorrect appearance for %q in %q: %+v", label, want, styles)
			}
		}
	}
	for _, tc := range []struct{ action, want string }{
		{"Check all", checked}, {"Check all", checked},
		{"Uncheck all", unchecked}, {"Uncheck all", unchecked},
	} {
		tapTask(t, ui, tc.action)
		check(tc.want)
		if ui.body.SelectedText() != "il" {
			t.Fatalf("%s lost selection", tc.action)
		}
	}
	for _, want := range []string{checked, original} {
		test.Tap(ui.undoButton)
		check(want)
	}
	for _, want := range []string{checked, unchecked} {
		test.Tap(ui.redoButton)
		check(want)
	}
}

func TestTasksUseActiveChecklist(t *testing.T) {
	const original = "- [ ] Bread\n\n- [ ] Tea\n- [ ] Cake"
	ui := selectionWindow(t, original)
	ui.doc.edit(len(original))
	ui.doc.selectRange(len(original), 6)
	tapTask(t, ui, "Check all")
	if ui.selected.Text != "- [ ] Bread\n\n- [x] Tea\n- [x] Cake" {
		t.Fatal("backwards selection changed the wrong list", ui.selected.Text)
	}
	if r := ui.doc.span; r == nil || r.anchor != len(original) || r.caret != 6 || ui.body.Text != "Cake" {
		t.Fatal("checking tasks lost the selection or active item")
	}
	tapTask(t, ui, "Uncheck all")
	if ui.selected.Text != original {
		t.Fatal("unchecking used a different list", ui.selected.Text)
	}
}

func TestClearCheckedHistory(t *testing.T) {
	const (
		original = "- [ ] Tea\n- [x] Coffee\n- [ ] Cake"
		checked  = "- [x] Tea\n- [x] Coffee\n- [ ] Cake"
		cleared  = "- [ ] Cake"
	)
	ui := selectionWindow(t, original)
	ui.doc.edit(len(original))
	ui.body.selectBytes(1, 3)
	var box *widget.Check
	for _, o := range test.LaidOutObjects(ui.doc.column) {
		if c, ok := o.(*widget.Check); ok {
			box = c
			break
		}
	}
	if box == nil {
		t.Fatal("missing checkbox")
	}
	check := func(want string) {
		t.Helper()
		if ui.selected.Text != want || ui.w.Canvas().Focused() != ui.body {
			t.Fatalf("want %q with focus, got %q and focus %T", want, ui.selected.Text, ui.w.Canvas().Focused())
		}
	}
	for _, want := range []string{checked, original, checked} {
		test.Tap(box)
		check(want)
	}
	tapTask(t, ui, "Clear checked")
	check(cleared)
	if ui.body.SelectedText() != "ak" {
		t.Fatal("clearing completed items lost the selection in a remaining item")
	}
	tapTask(t, ui, "Clear checked")
	for _, want := range []string{checked, original, checked, original} {
		test.Tap(ui.undoButton)
		check(want)
	}
	for _, want := range []string{checked, original, checked, cleared} {
		test.Tap(ui.redoButton)
		check(want)
	}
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
