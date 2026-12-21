package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func testPicture(t *testing.T) (fyne.URI, []byte) {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 160, 80))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Private name.png")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return storage.NewFileURI(path), data.Bytes()
}

func tapViewerButton(t *testing.T, ui *notesWindow, name string) {
	t.Helper()
	for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		if b, ok := obj.(*widget.Button); ok && b.Text == name {
			test.Tap(b)
			return
		}
	}
	t.Fatalf("missing viewer action %q", name)
}

func pictureInNote(t *testing.T, ui *notesWindow) *notePicture {
	t.Helper()
	for _, v := range ui.doc.column.Objects {
		if p, ok := v.(*notePicture); ok && p.loaded {
			return p
		}
	}
	t.Fatalf("missing inline preview in %q", ui.selected.Text)
	return nil
}

func TestDropAndResizeImage(t *testing.T) {
	ui, _ := testWindow(t)
	// The Fyne test driver executes Do callbacks on the calling thread.
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.focusBody()
	uri, data := testPicture(t)
	ui.body.SetText("Before\n\n- [ ] After")
	ui.doc.place(len(ui.selected.Text), true)
	first := ui.doc.rendered[0].view
	point := fyne.CurrentApp().Driver().AbsolutePositionForObject(first).AddXY(5, 5)
	ui.doc.dropImages(point, []fyne.URI{uri})
	text := ui.selected.Text
	paths := markdown.Images(text)
	if len(paths) != 1 || strings.Contains(text, "Private") || !strings.HasPrefix(text, "Before\n\n![") || !strings.HasSuffix(text, "\n\n- [ ] After") {
		t.Fatalf("bad drop placement: %q", text)
	}
	got, err := ui.book.Image(paths[0])
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("original attachment lost", err)
	}
	p := pictureInNote(t, ui)
	if p.picture.Image == nil || p.MinSize().Height != p.Size().Width/2 {
		t.Fatalf("image not fitted to note %+v", p.Size())
	}
	for _, o := range test.LaidOutObjects(ui.doc.column) {
		if c, ok := o.(*widget.Check); ok {
			test.Tap(c)
			test.Tap(c)
		}
	}
	test.Tap(p)
	var zoom *zoomView
	for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		switch v := obj.(type) {
		case *widget.Slider:
			t.Fatal("viewer still changes inline width")
		case *zoomView:
			zoom = v
		}
	}
	if zoom == nil {
		t.Fatal("missing image controls")
	}
	zoom.zoom(2)
	start := zoom.scroll.Offset
	zoom.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 10}})
	if zoom.scroll.Offset.X >= start.X {
		t.Fatal("cannot pan a zoomed image")
	}
	zoom.zoom(1)
	if !zoom.scroll.Offset.IsZero() {
		t.Fatal("Fit left an offset")
	}
	tapViewerButton(t, ui, "Done")
	dragCorner(t, ui, p, 3, 50)
	p = pictureInNote(t, ui)
	if p.block.Width != 50 || p.MinSize().Height != p.Size().Width/4 || !strings.Contains(ui.selected.Text, "width=50%") {
		t.Fatalf("image wasn't resized: %q", ui.selected.Text)
	}
	ui.w.Resize(fyne.NewSize(808, 510))
	if p.MinSize().Height != p.Size().Width/4 {
		t.Fatal("image width did not follow note")
	}
	test.Tap(p)
	tapViewerButton(t, ui, "Remove from note")
	if ui.w.Canvas().Overlays().Top() != nil {
		t.Fatal("removing an image should dismiss the viewer immediately")
	}
	if ui.selected.Text != "Before\n\n- [ ] After" {
		t.Fatal(ui.selected.Text)
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if p := pictureInNote(t, ui); p.block.Width != 50 {
		t.Fatal("undo did not restore the resized image")
	}
	ui.body.TypedShortcut(&fyne.ShortcutUndo{})
	if p := pictureInNote(t, ui); p.block.Width != 100 || ui.selected.Text != text {
		t.Fatal("undo did not restore the image width")
	}
}

type nativeDropWindow struct {
	fyne.Window
	ctx any
}

func (w nativeDropWindow) RunNative(f func(any)) { f(w.ctx) }

func TestWaylandImageDrop(t *testing.T) {
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.focusBody()
	uri, _ := testPicture(t)
	files := []fyne.URI{uri}
	ui.body.SetText("First\n\nSecond")
	ui.doc.place(2, false)
	window := ui.w
	ui.w = nativeDropWindow{window, driver.X11WindowContext{}}
	stale := fyne.NewPos(0, 0)
	ui.doc.dropImages(stale, files)
	if ui.selected.Text != "First\n\nSecond" {
		t.Fatal("X11 accepted a drop outside the editor")
	}
	ui.w = nativeDropWindow{window, driver.WaylandWindowContext{}}
	ui.editor.Hide()
	ui.doc.dropImages(stale, files)
	ui.editor.Show()
	overlay := widget.NewLabel("modal")
	ui.w.Canvas().Overlays().Add(overlay)
	ui.doc.dropImages(stale, files)
	ui.w.Canvas().Overlays().Remove(overlay)
	if ui.selected.Text != "First\n\nSecond" {
		t.Fatal("dropped into a hidden or covered note")
	}
	ui.doc.dropImages(stale, files)
	if text := ui.selected.Text; !strings.HasPrefix(text, "First\n\n![") ||
		!strings.HasSuffix(text, "\n\nSecond") || len(markdown.Images(text)) != 1 {
		t.Fatalf("Wayland did not use the active paragraph: %q", text)
	}
	ui.toggleSource()
	ui.body.setCursor(0)
	ui.doc.dropImages(fyne.NewPos(800, 480), files)
	if text := ui.selected.Text; !strings.HasSuffix(text, "\n\nSecond") || len(markdown.Images(text)) != 2 {
		t.Fatalf("Wayland did not use the source caret: %q", text)
	}
}

func TestImageDropGuards(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	uri, _ := testPicture(t)
	var work func()
	ui.doc.background = func(f func()) { work = f }
	ui.doc.dropImages(fyne.NewPos(0, 0), []fyne.URI{uri})
	if work != nil {
		t.Fatal("accepted a drop outside the editor")
	}
	ui.doc.addImages(0, []fyne.URI{uri})
	ui.create()
	work()
	if ui.selected.Text != "" {
		t.Fatal("attached an image to another note")
	}
	u, err := storage.ParseURI("https://example.invalid/image.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = readPicture(u); err == nil {
		t.Fatal("accepted a remote image")
	}
}

func TestMermaidEditor(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.doc.background = func(f func()) { f() }
	ui.body.SetText("```mermaid\nflowchart LR\n  A[Plan] --> B[Do]\n```")
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	p := pictureInNote(t, ui)
	if p.block.Kind != "mermaid" || p.picture.Image == nil || !strings.Contains(ui.selected.Text, "flowchart LR") {
		t.Fatal("diagram did not render")
	}
	count := 0
	ui.doc.writeImage = func(plain, rich string, data []byte) error {
		count++
		rendered, err := png.Decode(bytes.NewReader(data))
		if err != nil || rendered.Bounds() != p.picture.Image.Bounds() ||
			!strings.Contains(rich, "data:image/png;base64,") || strings.Contains(rich, "flowchart") {
			t.Fatal("diagram copy did not preserve the rendering", err)
		}
		return nil
	}
	test.Tap(p)
	view := ui.w.Canvas().Focused().(*zoomView)
	view.zoom(4)
	view.TypedShortcut(&fyne.ShortcutCopy{})
	tapViewerButton(t, ui, "Copy image")
	if count != 2 {
		t.Fatal("missing viewer copy action")
	}
	tapViewerButton(t, ui, "Edit source")
	if ui.body.Text != ui.selected.Text || !ui.doc.literal {
		t.Fatal("Mermaid source not editable")
	}
	ui.body.SetText(strings.Replace(ui.body.Text, "Plan", "Start", 1))
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	p = pictureInNote(t, ui)
	if p.picture.Image == nil || !strings.Contains(p.source(), "Start") {
		t.Fatal("edited diagram not rendered")
	}
	test.Tap(p)
	tapViewerButton(t, ui, "Edit source")
	ui.body.SetText(strings.Replace(ui.body.Text, "flowchart LR", "unknown-diagram", 1))
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	p = pictureInNote(t, ui)
	if p.picture.Image != nil || !strings.Contains(p.status.Text, "unknown-diagram") {
		t.Fatal("missing source fallback")
	}
	test.Tap(p)
	if !ui.doc.literal {
		t.Fatal("failed preview no longer editable")
	}
}
