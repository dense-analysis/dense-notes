package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func testWindow(t *testing.T) (*notesWindow, string) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	home := t.TempDir()
	b, err := notebook.Open(home, fixturePassword(t), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	w := a.NewWindow("Dense Notes")
	t.Cleanup(w.Close)
	return newWindow(w, b), home
}

func TestOfflineCredits(t *testing.T) {
	ui, _ := testWindow(t)
	ui.showLicense()
	if ui.w.Canvas().Overlays().Top() == nil {
		t.Fatal("missing credits and license")
	}
}

func TestOfflineEditor(t *testing.T) {
	ui, home := testWindow(t)
	a := fyne.CurrentApp()
	ui.create()
	ui.title.SetText("Meeting")
	ui.tags.SetText("work, sprint")
	ui.tags.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	ui.focusBody()
	a.Clipboard().SetContent("details")
	ui.body.paste(a.Clipboard(), "<b style='color:red'>details</b>")
	if ui.doc.source || ui.selected.Text != "**details**" || a.Clipboard().Content() != "details" {
		t.Fatalf("paste: %q", ui.selected.Text)
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.body.Text != "" {
		t.Fatalf("undo paste: %q", ui.body.Text)
	}
	ui.body.SetText("- [ ] one\n\n| Day | Time |\n| --- | --- |\n| Thu | 4 |")
	ui.doc.place(len(ui.selected.Text), true)
	for _, o := range test.LaidOutObjects(ui.doc.column) {
		if check, ok := o.(*widget.Check); ok {
			test.Tap(check)
			break
		}
	}
	ui.pin.OnTapped()
	ui.changeView("Pinned")
	ui.search.SetText("absent")
	if ui.selected.ID != "" {
		t.Fatal("search retained a stale note")
	}
	ui.changeView("#work")
	if ui.selected.Title != "Meeting" || !ui.selected.Pinned {
		t.Fatal("missing tagged note")
	}
	opened, err := notebook.Open(home, fixturePassword(t), false)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	notes := opened.List("Pinned", "Meeting")
	if len(notes) != 1 || !strings.HasPrefix(notes[0].Text, "- [x] one") {
		t.Fatalf("rendered task was not saved on disk: %#v", notes)
	}
}

func TestSearchSelectsTitleBeforePinnedBodyMatches(t *testing.T) {
	ui, _ := testWindow(t)
	for i, title := range []string{"Trip to the lake", "Agenda", "Journal"} {
		n := notebook.New()
		n.Title, n.Created = title, int64(i+1)
		if i > 0 {
			n.Pinned, n.Text = true, "Plan the lake trip"
		}
		if _, err := ui.book.Save(n); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ by, firstPin string }{{"Title", "Agenda"}, {"Created", "Journal"}} {
		ui.sortBy = tc.by
		ui.search.SetText("lake trip")
		if len(ui.notes) != 3 || ui.notes[0].Title != "Trip to the lake" || ui.selected.ID != ui.notes[0].ID ||
			ui.notes[1].Title != tc.firstPin {
			t.Fatalf("%s search selected %q from %+v", tc.by, ui.selected.Title, ui.notes)
		}
		ui.search.SetText("")
		if len(ui.notes) != 3 || ui.notes[0].Title != tc.firstPin || ui.selected.ID != ui.notes[0].ID {
			t.Fatalf("clearing search with %s sort selected %q", tc.by, ui.selected.Title)
		}
	}
}

func TestFocusedShortcutsAndSaveRetry(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	original := ui.selected.ID
	ui.title.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyE, Modifier: fyne.KeyModifierShortcutDefault})
	if !ui.doc.source {
		t.Fatal("source shortcut was lost while editing the title")
	}
	ui.toggleSource()

	// Simulate a missing mount and then a retry when it is restored.
	dir := ui.book.Folder()
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	ui.body.SetText("keep this draft")
	if ui.saveErr == nil {
		t.Fatal("failed write reported as successful")
	}
	ui.poll()
	if ui.selected.Text != "keep this draft" {
		t.Fatal("automatic refresh discarded the draft")
	}
	if err := os.Rename(dir+".old", dir); err != nil {
		t.Fatal(err)
	}
	ui.body.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyN, Modifier: fyne.KeyModifierShortcutDefault})
	if ui.selected.ID == original || ui.saveErr != nil {
		t.Fatal("new note did not retry the save")
	}
	notes := ui.book.List("All notes", "keep this draft")
	if len(notes) != 1 || notes[0].ID != original {
		t.Fatal("lost a draft when switching notes")
	}
}

func TestEditInPlace(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.title.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if ui.w.Canvas().Focused() != ui.body {
		t.Fatal("title Enter did not start editing")
	}
	text := "# Top\n\nHello **world**!\n\n- [ ] Walk\n\n| Item | Count |\n| --- | --- |\n| 飲料 | 20 |"
	ui.body.SetText(text)
	ui.doc.place(len(text), true)
	var marked, cell *richBlock
	var task *widget.Check
	for _, v := range test.LaidOutObjects(ui.doc.column) {
		switch x := v.(type) {
		case *richBlock:
			if x.String() == "Hello world!" {
				marked = x
			}
			if x.String() == "20" {
				cell = x
			}
		case *widget.Check:
			task = x
		}
	}
	if marked == nil || cell == nil || task == nil {
		t.Fatal("formatted elements missing")
	}
	x := float32(5) + fyne.MeasureText("Hello ", 14, fyne.TextStyle{}).Width + fyne.MeasureText("wo", 14, fyne.TextStyle{Bold: true}).Width
	marked.Tapped(&fyne.PointEvent{Position: fyne.NewPos(x, 12)})
	ui.body.TypedRune('界')
	want := strings.Replace(text, "world", "wo界rld", 1)
	if ui.selected.Text != want {
		t.Fatalf("incorrect insertion in bold text: %q", ui.selected.Text)
	}
	test.Tap(task)
	want = strings.Replace(want, "[ ]", "[x]", 1)
	if ui.selected.Text != want {
		t.Fatalf("checkbox offset after edit: %q", ui.selected.Text)
	}
	cell.Tapped(&fyne.PointEvent{Position: fyne.NewPos(5+fyne.MeasureText("2", 14, fyne.TextStyle{}).Width, 12)})
	ui.body.TypedRune('5')
	if ui.selected.Text != strings.Replace(want, "20", "250", 1) {
		t.Fatalf("table insertion: %q", ui.selected.Text)
	}
	ui.toggleSource()
	if ui.body.Text != ui.selected.Text {
		t.Fatal("source omitted part of the note")
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != want {
		t.Fatalf("undo across modes: %q", ui.selected.Text)
	}
	ui.body.TypedShortcut(&fyne.ShortcutRedo{})
	if ui.selected.Text != strings.Replace(want, "20", "250", 1) {
		t.Fatalf("redo: %q", ui.selected.Text)
	}
}

func TestKeyboardEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	test.Type(ui.body, "# First")
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	test.Type(ui.body, "Second")
	if ui.selected.Text != "# First\nSecond" || ui.body.Text != "Second" {
		t.Fatalf("line insertion: %q in %q", ui.body.Text, ui.selected.Text)
	}
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyHome})
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
	ui.body.TypedRune('!')
	if ui.selected.Text != "# First!\nSecond" {
		t.Fatalf("keyboard movement: %q", ui.selected.Text)
	}
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
	if ui.selected.Text != "# First!Second" {
		t.Fatalf("join: %q", ui.selected.Text)
	}
	ui.body.TypedShortcut(&fyne.ShortcutSelectAll{})
	test.Type(ui.body, "New")
	if ui.selected.Text != "New" {
		t.Fatalf("replacement: %q", ui.selected.Text)
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != "# First!Second" {
		t.Fatalf("undo: %q", ui.selected.Text)
	}
}

func TestTagEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.w.Canvas().Focus(ui.tags)
	test.Type(ui.tags, "Travel, #Ideas")
	ui.focusBody()
	if !slices.Equal(ui.selected.Tags, []string{"Travel", "Ideas"}) || ui.tags.Text != "" {
		t.Fatalf("tags: %v field: %q", ui.selected.Tags, ui.tags.Text)
	}
	buttons := ui.chips.Objects[0].(*fyne.Container).Objects[1].(*fyne.Container).Objects
	test.Tap(buttons[1].(*widget.Button))
	if !slices.Equal(ui.selected.Tags, []string{"Ideas"}) {
		t.Fatalf("remove chip: %v", ui.selected.Tags)
	}
	ui.addTags([]string{"Ideas", "Travel"})
	if !slices.Equal(ui.selected.Tags, []string{"Ideas", "Travel"}) {
		t.Fatalf("reuse tags: %v", ui.selected.Tags)
	}
}

func TestEditorReusesBlocks(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.body.SetText("# Heading\n\n- [x] Task\n")
	ui.doc.place(len(ui.selected.Text), true)
	rows := slices.Clone(ui.doc.column.Objects)
	ui.body.TypedRune('a')
	ui.w.Resize(fyne.NewSize(1050, 650))
	ui.poll()
	if !slices.Equal(rows, ui.doc.column.Objects) {
		t.Fatal("typing or resizing rebuilt inactive blocks")
	}
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if rows[0] != ui.doc.column.Objects[0] {
		t.Fatal("Enter discarded an unrelated block")
	}
}

func TestTagRename(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.addTags([]string{"Travel", "Research"})
	ui.create()
	ui.addTags([]string{"Travel", "Research"})
	buttons := ui.chips.Objects[0].(*fyne.Container).Objects[1].(*fyne.Container).Objects
	test.Tap(buttons[0].(*widget.Button))
	name, ok := ui.w.Canvas().Focused().(*widget.Entry)
	if !ok || name.Text != "Travel" {
		t.Fatalf("expected the existing tag editor, got %T", ui.w.Canvas().Focused())
	}
	for _, invalid := range []string{"", "   # ", "Research", "A,B"} {
		name.SetText(invalid)
		name.OnSubmitted(invalid)
		if name.Validate() == nil || ui.w.Canvas().Overlays().Top() == nil || ui.selected.Tags[0] != "Travel" {
			t.Fatalf("accepted invalid tag %q", invalid)
		}
	}
	name.SetText(" #Fieldwork ")
	name.OnSubmitted(name.Text)
	if ui.selected.Tags[0] != "Fieldwork" || len(ui.book.List("#Travel", "")) != 1 || len(ui.book.List("#Fieldwork", "")) != 1 {
		t.Fatalf("rename was not local to the note: %v", ui.selected.Tags)
	}
}

func TestFormattedPasteAndCheckboxUndo(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent("from clipboard")
	ui.body.paste(clip, "<p>Keep <strong>this</strong></p><ul><li><input type='checkbox'>Task</li></ul>")
	checked := func() bool {
		t.Helper()
		for _, o := range test.LaidOutObjects(ui.doc.column) {
			if box, ok := o.(*widget.Check); ok {
				return box.Checked
			}
		}
		t.Fatal("missing interactive checkbox")
		return false
	}
	if checked() {
		t.Fatal("new task was already checked")
	}
	for _, o := range test.LaidOutObjects(ui.doc.column) {
		if box, ok := o.(*widget.Check); ok {
			test.Tap(box)
			break
		}
	}
	if !checked() {
		t.Fatal("task tap had no effect")
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if checked() {
		t.Fatal("undo left the task checked")
	}
	ui.body.TypedShortcut(&fyne.ShortcutRedo{})
	if !checked() {
		t.Fatal("redo did not restore the task")
	}
	ui.toggleSource()
	if !strings.Contains(ui.body.Text, "**this**") || !strings.Contains(ui.body.Text, "[x] Task") {
		t.Fatalf("source: %q", ui.body.Text)
	}
	ui.toggleSource()
	if !checked() {
		t.Fatal("source toggle lost the task")
	}
	before := ui.selected.Text
	ui.body.TypedRune('界')
	if ui.selected.Text != before+"\n\n界" {
		t.Fatalf("insertion at end of note: %q", ui.selected.Text)
	}
}

func TestWrappedClickAfterResize(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	text := strings.Repeat("wrap me softly ", 20) + "last word"
	ui.body.SetText(text)
	ui.doc.place(len(text), true)
	ui.w.Resize(fyne.NewSize(970, 610))
	var rich *richBlock
	for _, o := range test.LaidOutObjects(ui.doc.column) {
		if b, ok := o.(*richBlock); ok {
			rich = b
			break
		}
	}
	if rich == nil {
		t.Fatal("missing paragraph")
	}
	lines := rich.renderer.Objects()
	if len(lines) < 2 {
		t.Fatal("test paragraph did not wrap")
	}
	last := lines[len(lines)-1]
	p := last.Position().Add(fyne.NewPos(last.Size().Width+2, 5))
	rich.Tapped(&fyne.PointEvent{Position: p})
	ui.body.TypedRune('!')
	if ui.selected.Text != text+"!" {
		t.Fatalf("wrapped click misplaced the insertion: %q", ui.selected.Text)
	}
}

func TestSingleTaskPaste(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent("- [ ] Walk")
	ui.body.paste(clip, "")
	if ui.selected.Text != clip.Content() || len(ui.doc.rendered) != 1 {
		t.Fatalf("pasted task did not render: %q", ui.selected.Text)
	}
	ui.doc.edit(7)
	ui.w.Canvas().Focus(ui.title)
	if ui.body.Text != "" || ui.selected.Text != clip.Content() {
		t.Fatal("leaving the active task did not restore its checkbox")
	}
	ui.create()
	ui.focusBody()
	clip.SetContent("plain")
	ui.body.paste(clip, "")
	ui.body.TypedRune('!')
	if ui.selected.Text != "plain!" {
		t.Fatalf("plain paste moved the cursor: %q", ui.selected.Text)
	}
}

func TestNewNoteOpensFormatted(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.toggleSource()
	ui.body.SetText("# Hello")
	ui.create()
	if ui.doc.source || ui.modeButton.Text != "Markdown" {
		t.Fatal("new note started in source mode")
	}
}
