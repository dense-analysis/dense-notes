package main

import (
	"slices"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestNoteUndoAcrossFields(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	for _, b := range []*widget.Button{ui.undoButton, ui.redoButton} {
		if b.Text != "" || b.Icon == nil || b.Importance != widget.LowImportance || !b.Disabled() {
			t.Fatal("history buttons should start as disabled icons")
		}
	}
	test.Type(ui.title, "Café")
	ui.tags.SetText("one, two")
	ui.commitTags()
	ui.focusBody()
	test.Type(ui.body, "🎹")
	test.Tap(ui.pin)
	if ui.undoButton.Disabled() || !ui.redoButton.Disabled() {
		t.Fatal("new edits should enable undo")
	}
	test.Tap(ui.undoButton)
	if ui.selected.Pinned || ui.selected.Text != "🎹" || ui.redoButton.Disabled() {
		t.Fatal("undo did not isolate the pin change")
	}
	ui.title.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != "" || ui.selected.Title != "Café" || ui.w.Canvas().Focused() != ui.body {
		t.Fatal("title shortcut should undo the most recent note edit")
	}
	ui.tags.TypedShortcut(&fyne.ShortcutUndo{})
	if len(ui.selected.Tags) != 0 || len(ui.chips.Objects) != 0 {
		t.Fatal("undo did not remove committed tags")
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Title != "" || ui.title.Text != "" || !ui.undoButton.Disabled() {
		t.Fatal("title typing should be one undoable edit")
	}
	ui.title.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyZ, Modifier: fyne.KeyModifierShortcutDefault | fyne.KeyModifierShift})
	if ui.selected.Title != "Café" || ui.title.byteOffset() != len("Café") {
		t.Fatal("shift redo failed to restore title and cursor")
	}
	test.Tap(ui.redoButton)
	if !slices.Equal(ui.selected.Tags, []string{"one", "two"}) || len(ui.chips.Objects) != 2 {
		t.Fatal("redo lost tags")
	}
	ui.selected.Tags = slices.Delete(ui.selected.Tags, 0, 1)
	ui.save()
	if !ui.redoButton.Disabled() {
		t.Fatal("new edit should discard the future")
	}
	test.Tap(ui.undoButton)
	if !slices.Equal(ui.selected.Tags, []string{"one", "two"}) {
		t.Fatal("tag history shared a mutable backing slice")
	}
}

func TestUndoSurvivesNavigationButNotNewRevision(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	first := ui.selected.ID
	ui.create()
	second := ui.selected.ID
	selectID := func(id string) {
		t.Helper()
		i := slices.IndexFunc(ui.notes, func(n notebook.Note) bool { return id == n.ID })
		if i < 0 {
			t.Fatal("note not in list")
		}
		ui.list.Select(i)
		if ui.selected.ID != id {
			t.Fatal("wrong selection")
		}
	}
	ui.focusBody()
	test.Type(ui.body, "two")
	selectID(first)
	if !ui.undoButton.Disabled() {
		t.Fatal("undo leaked between notes")
	}
	test.Type(ui.body, "one")
	selectID(second)
	if ui.selected.Text != "two" {
		t.Fatal("quick switch lost latest edit")
	}
	test.Tap(ui.undoButton)
	if ui.selected.Text != "" {
		t.Fatal("wrong undo target")
	}
	selectID(first)
	if ui.selected.Text != "one" {
		t.Fatal("stale note after switching")
	}
	selectID(second)
	test.Tap(ui.redoButton)
	if ui.selected.Text != "two" {
		t.Fatal("forgot redo on navigation")
	}
	remote := ui.selected
	remote.Text = "x"
	if _, err := ui.book.Save(remote); err != nil {
		t.Fatal(err)
	}
	ui.poll()
	if ui.selected.Text != "x" || !ui.undoButton.Disabled() || !ui.redoButton.Disabled() {
		t.Fatal("incoming change did not invalidate old undo offsets")
	}
}

func TestUndoRacingSyncKeepsBothVersions(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	test.Type(ui.body, "original")
	ui.addTags([]string{"mine"})
	remote := ui.selected
	remote.Text = "other machine"
	if _, err := ui.book.Save(remote); err != nil {
		t.Fatal(err)
	}
	test.Tap(ui.undoButton)
	if ui.selected.ID == remote.ID || !ui.selected.HasConflict || ui.selected.Text != "original" || len(ui.selected.Tags) != 0 {
		t.Fatal("undo overwrote the incoming revision")
	}
	test.Tap(ui.redoButton)
	if len(ui.book.Conflicts(remote.ID)) != 2 || !slices.Equal(ui.selected.Tags, []string{"mine"}) {
		t.Fatal("redo lost a conflict or reverted its identity")
	}
}

func historyMenu(t *testing.T, ui *notesWindow) (*widget.List, *widget.Button) {
	t.Helper()
	for _, item := range ui.actions().Items {
		if item.Label == "Version history…" {
			item.Action()
			break
		}
	}
	var list *widget.List
	var restore *widget.Button
	for _, o := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		switch v := o.(type) {
		case *widget.List:
			list = v
		case *widget.Button:
			if v.Text == "Restore version" {
				restore = v
			}
		}
	}
	if list == nil || restore == nil {
		t.Fatal("missing version controls")
	}
	return list, restore
}

func TestVersionPreviewRestoreAndUndo(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.w.Resize(fyne.NewSize(808, 510))
	n := notebook.New("work")
	n.Title, n.Text = "Original", "- [ ] Café"
	ui.insert(n)
	ui.pin.OnTapped()
	ui.title.SetText("Latest")
	ui.focusBody()
	ui.body.SetText("More")
	latest := ui.selected
	list, restore := historyMenu(t, ui)
	if list.Length() < 2 || restore.Disabled() {
		t.Fatal("no selectable earlier version")
	}
	list.Select(0)
	if !restore.Disabled() || ui.selected.Revision != latest.Revision {
		t.Fatal("current version should only be previewed")
	}
	list.Select(list.Length() - 1)
	tapViewerButton(t, ui, "Markdown")
	preview := false
	for _, o := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		if label, ok := o.(*widget.Label); ok && label.Selectable && label.Text == n.Text {
			preview = true
		}
	}
	if !preview || restore.Disabled() || ui.doc.source {
		t.Fatal("Markdown preview should be selectable and independent of the editor")
	}
	test.Tap(restore)
	if ui.selected.ID != n.ID || ui.selected.Title != n.Title || ui.selected.Text != n.Text || ui.selected.Pinned || ui.selected.Updated <= latest.Updated {
		t.Fatal("restore failed to save original content as new edit")
	}
	test.Tap(ui.undoButton)
	if ui.selected.Title != latest.Title || ui.selected.Text != latest.Text || !ui.selected.Pinned {
		t.Fatal("restore should be undone in one step")
	}
	test.Tap(ui.redoButton)
	if ui.selected.Title != n.Title || ui.selected.Text != n.Text || ui.selected.Pinned {
		t.Fatal("restore redo lost content or metadata")
	}
}

func TestVersionPreviewRejectsConcurrentChange(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.title.SetText("before sync")
	_, restore := historyMenu(t, ui)
	remote := ui.selected
	remote.Title = "remote"
	if _, err := ui.book.Save(remote); err != nil {
		t.Fatal(err)
	}
	ui.poll()
	test.Tap(restore)
	if ui.selected.Title != "remote" || ui.w.Canvas().Overlays().Top() == nil || !ui.undoButton.Disabled() {
		t.Fatal("stale version preview replaced a concurrent edit")
	}
}

func TestUndoAfterArchiveAndTrash(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	id := ui.selected.ID
	for _, action := range []struct{ label, view string }{{"Archive", "Archived"}, {"Move to trash", "Trash"}} {
		for _, item := range ui.actions().Items {
			if item.Label == action.label {
				item.Action()
				break
			}
		}
		if ui.view != "All notes" || ui.selected.ID != "" || len(ui.notes) != 0 {
			t.Fatalf("%s should leave the empty source list open", action.label)
		}
		ui.changeView(action.view)
		if ui.selected.ID != id || ui.undoButton.Disabled() {
			t.Fatalf("%s made Undo unreachable", action.label)
		}
		test.Tap(ui.undoButton)
		if ui.selected.ID != id || ui.view != "All notes" || ui.selected.Trashed || ui.selected.Archived {
			t.Fatalf("undo did not recover from %s", action.label)
		}
		test.Tap(ui.redoButton)
		if ui.selected.ID != id || ui.view != action.view {
			t.Fatalf("redo lost the note after %s", action.label)
		}
		test.Tap(ui.undoButton)
	}
}

func TestMoveKeepsFilteredList(t *testing.T) {
	ui, _ := testWindow(t)
	ui.changeView("#Work")
	ui.sortBy = "Title"
	for _, title := range []string{"Task A", "Task B", "Task C"} {
		ui.create()
		ui.title.SetText(title)
	}
	ui.search.SetText("Task")
	ui.list.Select(1)
	for _, step := range []struct{ action, next string }{{"Archive", "Task C"}, {"Move to trash", "Task A"}} {
		for _, item := range ui.actions().Items {
			if item.Label == step.action {
				item.Action()
				break
			}
		}
		if ui.view != "#Work" || ui.search.Text != "Task" || ui.selected.Title != step.next {
			t.Fatalf("%s left %q, search %q, selected %q", step.action, ui.view, ui.search.Text, ui.selected.Title)
		}
	}
}

func TestUndoKeepsDraftTagsAndTitlePasteSeparate(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	test.Type(ui.title, "a")
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent("b")
	ui.title.TypedShortcut(&fyne.ShortcutPaste{Clipboard: clip})
	test.Type(ui.title, "c")
	ui.w.Canvas().Focus(ui.tags)
	test.Type(ui.tags, "x")
	ui.tags.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.tags.Text != "" || ui.selected.Title != "abc" {
		t.Fatal("draft tag shortcut changed the note")
	}
	ui.tags.TypedShortcut(&fyne.ShortcutRedo{})
	if ui.tags.Text != "x" || ui.selected.Title != "abc" {
		t.Fatal("redo did not recover the draft tag")
	}
	ui.commitTags()
	ui.tags.TypedShortcut(&fyne.ShortcutUndo{})
	if len(ui.selected.Tags) != 0 {
		t.Fatal("undo of committed tags failed")
	}
	for _, want := range []string{"ab", "a", ""} {
		test.Tap(ui.undoButton)
		if ui.title.Text != want {
			t.Fatalf("undo gave title %q, want %q", ui.title.Text, want)
		}
	}
}

func TestUndoSeparatesNavigationAndVersionRestoreFromTyping(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	n := notebook.New()
	n.Text = "ba"
	ui.insert(n)
	ui.toggleSource()
	ui.body.SetText("b")
	_, restore := historyMenu(t, ui)
	test.Tap(restore)
	ui.body.setCursor(2)
	test.Type(ui.body, "r")
	test.Tap(ui.undoButton)
	if ui.selected.Text != "ba" {
		t.Fatal("typing merged with restored version")
	}
	test.Tap(ui.undoButton)
	if ui.selected.Text != "b" {
		t.Fatal("could not undo restore")
	}
	test.Tap(ui.redoButton)
	test.Type(ui.body, "t")
	if ui.selected.Text != "bat" {
		t.Fatalf("redo caret gave %q", ui.selected.Text)
	}
	test.Tap(ui.undoButton)
	if ui.selected.Text != "ba" {
		t.Fatal("typing merged with redo")
	}
	test.Type(ui.body, "n")
	if ui.selected.Text != "ban" {
		t.Fatal("post-undo caret misplaced")
	}
	second := notebook.New()
	ui.insert(second)
	test.Type(ui.title, "other")
	ui.changeView("All notes")
	ui.list.Select(slices.IndexFunc(ui.notes, func(current notebook.Note) bool { return current.ID == n.ID }))
	ui.doc.place(3, false)
	test.Type(ui.body, "d")
	test.Tap(ui.undoButton)
	if ui.selected.Text != "ban" {
		t.Fatal("typing merged across note switch")
	}
}

func TestHeadingShortcutDoesNotConsumeVersionRestore(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	n := notebook.New()
	n.Text = "# #Title"
	ui.insert(n)
	ui.pin.OnTapped()
	ui.toggleSource()
	ui.body.SetText("# Title")
	ui.toggleSource()
	list, restore := historyMenu(t, ui)
	list.Select(list.Length() - 1)
	test.Tap(restore)
	ui.doc.place(len("# #"), false)
	ui.body.TypedRune(' ')
	if ui.selected.Text != "# Title" {
		t.Fatal("heading shortcut failed")
	}
	test.Tap(ui.undoButton)
	if ui.selected.Text != n.Text || ui.selected.Pinned {
		t.Fatal("heading undo lost restored literal hash")
	}
	test.Tap(ui.undoButton)
	if ui.selected.Text != "# Title" || !ui.selected.Pinned {
		t.Fatal("heading conversion consumed version history")
	}
}

func TestUndoButtonsKeepActiveCell(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	tapTool(t, ui, "Table")
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyTab})
	test.Type(ui.body, "茶")
	test.Tap(ui.undoButton)
	if c := ui.doc.cell; c == nil || c.row != 0 || c.col != 1 || ui.body.Text != "" || ui.w.Canvas().Focused() != ui.body {
		t.Fatal("undo left the table cell")
	}
	test.Tap(ui.redoButton)
	if c := ui.doc.cell; c == nil || c.row != 0 || c.col != 1 || ui.body.Text != "茶" || ui.body.byteOffset() != len("茶") {
		t.Fatal("redo lost the table caret")
	}
}

func TestVersionPreviewCannotReplaceAnotherNote(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.title.SetText("Original")
	first := ui.selected
	_, restore := historyMenu(t, ui)
	ui.create()
	ui.title.SetText("Other")
	second := ui.selected
	test.Tap(restore)
	if ui.selected.Revision != second.Revision || ui.w.Canvas().Overlays().Top() == nil {
		t.Fatal("stale picker replaced a different note")
	}
	if !slices.ContainsFunc(ui.book.List("All notes", ""), func(n notebook.Note) bool { return n.Revision == first.Revision }) {
		t.Fatal("stale picker silently restored the previous note")
	}
	if len(ui.doc.undoStack) != 1 || ui.doc.undoStack[0].fields.next.title != "Other" {
		t.Fatal("a second note inherited the wrong undo stack")
	}
}

func TestVersionPreviewUsesReadOnlyNoteBlocks(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.w.Resize(fyne.NewSize(808, 510))
	_, data := testPicture(t)
	path, err := ui.book.AddImage(data)
	if err != nil {
		t.Fatal(err)
	}
	n := notebook.New("work")
	n.Title = "Original"
	n.Text = "# Heading\n\n- [x] **Done**\n\n| Head |\n|---|\n| Cell |\n\n![Map](" + path + ")"
	ui.insert(n)
	ui.toggleSource()
	ui.body.SetText("Short")
	latest := ui.selected
	undo := len(ui.doc.undoStack)
	_, restore := historyMenu(t, ui)
	overlay := ui.w.Canvas().Overlays().Top()
	var task *widget.Check
	var picture *notePicture
	var current, previous *noteRow
	styles := make(map[string]fyne.TextStyle)
	for _, o := range test.LaidOutObjects(overlay) {
		switch v := o.(type) {
		case *input, *clickArea, *richBlock:
			t.Fatalf("editable %T in snapshot", o)
		case *noteRow:
			if v.meta.Text == "Current version" {
				current = v
			} else {
				previous = v
			}
		case *widget.Check:
			task = v
		case *notePicture:
			picture = v
		case *widget.RichText:
			for _, segment := range v.Segments {
				if text, ok := segment.(*widget.TextSegment); ok {
					styles[strings.TrimSpace(text.Text)] = text.Style.TextStyle
				}
			}
		}
	}
	if current == nil || previous == nil || !previous.ring.Visible() || previous.title.Text != n.Name() {
		t.Fatal("version list is missing the regular note rows or task ring")
	}
	if !styles["Heading"].Bold || !styles["Head"].Bold || !styles["Done"].Bold ||
		!styles["Done"].Strikethrough {
		t.Fatalf("missing heading, table or task styles: %v", styles)
	}
	if task == nil || !task.Checked || !task.Disabled() || task.OnChanged != nil {
		t.Fatal("snapshot needs the saved, read-only task state")
	}
	if picture == nil || !picture.loaded || picture.picture.Image == nil || len(picture.corners) != 0 {
		t.Fatal("snapshot should show the saved image without resize handles")
	}
	test.Tap(task)
	test.Tap(picture)
	view, ok := ui.w.Canvas().Focused().(*zoomView)
	if !ok || view.remove != nil {
		t.Fatal("preview picture needs read-only zoom")
	}
	view.zoom(2)
	view.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if ui.w.Canvas().Overlays().Top() == overlay {
		t.Fatal("Delete closed the preview image")
	}
	tapViewerButton(t, ui, "Done")
	picture.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: 40}})
	picture.DragEnd()
	if !task.Checked || ui.w.Canvas().Overlays().Top() != overlay || picture.drag != nil {
		t.Fatal("read-only blocks accepted editing actions")
	}
	test.TapSecondary(previous)
	test.Tap(current)
	if !restore.Disabled() || ui.w.Canvas().Overlays().Top() != overlay {
		t.Fatal("version rows should only change the preview")
	}
	test.Tap(previous)
	if restore.Disabled() {
		t.Fatal("tapping a saved version did not enable Restore")
	}
	tapViewerButton(t, ui, "Cancel")
	if ui.selected.Revision != latest.Revision || !ui.doc.source || ui.body.Text != "Short" || len(ui.doc.undoStack) != undo {
		t.Fatal("browsing versions changed the live editor")
	}
}
