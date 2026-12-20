package main

import (
	"strings"
	"testing"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// Returning from table and Mermaid editing must restore just the two
// insertion controls. The note menu still offers a file picker and raw copy.
func TestNoteActionsAfterRichEdits(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.focusBody()
	d, e := ui.doc, ui.body
	toolbar := func() {
		t.Helper()
		if !d.formatBar.Visible() || d.cellBar.Visible() || len(d.formatBar.Objects) != 2 {
			t.Fatal("wrong toolbar after leaving structured content")
		}
		for i, label := range []string{"Checklist", "Table"} {
			b, ok := d.formatBar.Objects[i].(*widget.Button)
			if !ok || b.Text != label || b.Disabled() || !b.Visible() {
				t.Fatalf("missing %s", label)
			}
		}
	}
	toolbar()
	tapTool(t, ui, "Table")
	if d.formatBar.Visible() || !d.cellBar.Visible() {
		t.Fatal("insertion tools overlap table controls")
	}
	test.Type(e, "Route")
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	test.Type(e, "_Ferry_ | **Bus**")
	tapTool(t, ui, "Done")
	toolbar()
	const diagram = "~~~mermaid\nflowchart LR\nA[Start] --> B[Finish]\n~~~"
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent(diagram)
	e.paste(clip, "")
	p := pictureInNote(t, ui)
	if p.block.Kind != "mermaid" || p.picture.Image == nil {
		t.Fatal("pasted Mermaid did not preview after the table")
	}
	test.Tap(p)
	tapViewerButton(t, ui, "Edit source")
	toolbar()
	e.setCursor(strings.Index(e.Text, "Finish"))
	test.Type(e, "Early ")
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	toolbar()
	before := ui.selected.Text
	ui.w.Resize(fyne.NewSize(808, 510))
	ui.w.Resize(fyne.NewSize(1190, 740))
	ui.toggleSource()
	toolbar()
	if e.Text != before || !strings.Contains(before, "_Ferry_ \\| **Bus**") ||
		!strings.HasSuffix(before, strings.Replace(diagram, "Finish", "Early Finish", 1)) {
		t.Fatalf("source lost styled cell or edited diagram: %q", e.Text)
	}
	ui.toggleSource()
	toolbar()
	var picker, copySource bool
	for _, item := range ui.actions().Items {
		switch item.Label {
		case "Insert image…":
			picker = !item.Disabled && item.Action != nil
		case "Copy Markdown":
			item.Action()
			copySource = clip.Content() == before
		}
	}
	if !picker || !copySource {
		t.Fatal("missing image picker or full Markdown copy")
	}
}

func TestResizePictureAfterEditingPreviousBlock(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.focusBody()
	d := ui.doc
	test.Type(ui.body, "See _lake_")
	uri, _ := testPicture(t)
	d.addImages(d.cursor(), []fyne.URI{uri})
	p := pictureInNote(t, ui)
	d.edit(strings.Index(ui.selected.Text, "lake") + 1)
	test.Type(ui.body, "🌊")
	if !strings.HasPrefix(ui.selected.Text, "See _l🌊ake_") {
		t.Fatal("previous paragraph lost inline formatting")
	}
	ui.w.Resize(fyne.NewSize(884, 554))
	test.Tap(p)
	for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		if slider, ok := obj.(*widget.Slider); ok {
			slider.SetValue(30)
		}
	}
	tapViewerButton(t, ui, "Done")
	blocks := markdown.Parse(ui.selected.Text)
	if len(blocks) != 2 || blocks[1].Kind != "image" || blocks[1].Width != 30 ||
		!strings.HasPrefix(ui.selected.Text, "See _l🌊ake_\n\n![") {
		t.Fatalf("resizing used the image's stale source position: %q", ui.selected.Text)
	}
}

func TestReplaceEntireNoteKeepsRichEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	const original = "Title\n\n**A paragraph**\n\n- [ ] Task"
	const replacement = "_New_"
	ui.doc.store(original)
	ui.doc.place(len("Title\n\n**A"), false)
	e := ui.body
	e.TypedShortcut(&fyne.ShortcutSelectAll{})
	test.Type(e, replacement)
	if ui.selected.Text != replacement || ui.doc.source || e.Text != "New" || !e.live.active() {
		t.Fatalf("replacement lost rich editing: visible %q source %q", e.Text, ui.selected.Text)
	}
	// The editor may combine adjacent keystrokes into one undo step.
	for range len(replacement) {
		e.TypedShortcut(&fyne.ShortcutUndo{})
		if ui.selected.Text == original {
			break
		}
	}
	if ui.selected.Text != original {
		t.Fatal("undo lost original note", ui.selected.Text)
	}
}

func TestSameTimestampRefresh(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.title.SetText("Newest version")
	current := ui.selected
	previous := current
	previous.Title, previous.Revision = "Previous", "old-revision"
	ui.showNote(previous)
	ui.refresh(false)
	if ui.title.Text != current.Title || ui.selected.Revision != current.Revision {
		t.Fatal("editor retained a different version with the same timestamp")
	}
	row := newRow().(*noteRow)
	row.update(previous, true)
	row.update(current, true)
	if row.title.Text != current.Title {
		t.Fatal("list retained a different version with the same timestamp")
	}
}

func TestChecklistBeforePicture(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	d := ui.doc
	d.background = func(f func()) { f() }
	uri, _ := testPicture(t)
	test.Type(ui.body, "Before")
	d.addImages(d.cursor(), []fyne.URI{uri})
	image := pictureInNote(t, ui).block.Image
	d.place(len("Before\n"), false)
	tapTool(t, ui, "Checklist")
	test.Type(ui.body, "**Pack**")
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	test.Type(ui.body, "_Leave_")
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	p := pictureInNote(t, ui)
	if p.block.Image != image || !strings.HasPrefix(ui.selected.Text, "Before\n- [ ] **Pack**\n- [ ] _Leave_\n![") {
		t.Fatalf("task absorbed the adjacent picture: %q", ui.selected.Text)
	}
	test.Tap(p)
	tapViewerButton(t, ui, "Remove from note")
	if ui.selected.Text != "Before\n- [ ] **Pack**\n- [ ] _Leave_\n" {
		t.Fatalf("removing the picture changed the task: %q", ui.selected.Text)
	}
}
