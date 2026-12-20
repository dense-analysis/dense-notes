package main

import (
	"math"
	"strings"
	"testing"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
)

func pictureFixture(t *testing.T, before, after string) (*notesWindow, *notePicture) {
	t.Helper()
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.focusBody()
	_, data := testPicture(t)
	path, err := ui.book.AddImage(data)
	if err != nil {
		t.Fatal(err)
	}
	src := before + "![Lake](" + path + " \"width=80%\")" + after
	ui.doc.store(src)
	ui.doc.place(len(src), true)
	return ui, pictureInNote(t, ui)
}

func center(o fyne.CanvasObject) fyne.Position {
	return fyne.CurrentApp().Driver().AbsolutePositionForObject(o).AddXY(o.Size().Width/2, o.Size().Height/2)
}

func dragCorner(t *testing.T, ui *notesWindow, p *notePicture, index, width int) {
	t.Helper()
	h := p.corners[index]
	dx := float32(width-p.block.Width) * p.Size().Width * h.x / 200
	test.Drag(ui.w.Canvas(), center(h), dx, 0)
	if got := pictureInNote(t, ui).block.Width; got != width {
		t.Fatalf("dragging corner %d got %d%%, want %d%%", index, got, width)
	}
}

func TestImageCornerDrag(t *testing.T) {
	ui, p := pictureFixture(t, "Before\n\n", "\n\nAfter")
	p.MouseIn(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(p.Size().Width/2, 20)}})
	for i, h := range p.corners {
		if !h.dot.Visible() {
			t.Fatalf("corner %d hidden on hover", i)
		}
	}
	p.MouseOut()
	for i, w := range []int{55, 95, 65, 100} {
		dragCorner(t, ui, p, i, w)
		if pictureInNote(t, ui) != p || math.Abs(float64(p.picture.Size().Width-2*p.picture.Size().Height)) > .01 {
			t.Fatal("drag lost preview or aspect ratio")
		}
	}
	before := ui.selected.Text
	n := len(ui.doc.undoStack)
	h := p.corners[0]
	for range 10 {
		h.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: 5}})
	}
	if p.width() >= 100 || ui.selected.Text != before || len(ui.doc.undoStack) != n {
		t.Fatal("drag must preview without writing intermediates")
	}
	ui.w.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	h.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: 5}})
	h.DragEnd()
	if ui.selected.Text != before || p.width() != 100 {
		t.Fatal("Escape did not cancel")
	}
	h.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: 100}})
	h.DragEnd()
	if len(ui.doc.undoStack) != n+1 {
		t.Fatal("resize not one undo")
	}
	ui.doc.undo(false)
	if ui.selected.Text != before {
		t.Fatal("undo lost image")
	}
}

func TestImageMoveAndDelete(t *testing.T) {
	ui, p := pictureFixture(t, "First\n\n", "\n\nLast")
	d := ui.doc
	original := ui.selected.Text
	path := p.block.Image
	target := d.rendered[0].view
	drop := center(target).AddXY(0, -target.Size().Height/3)
	p.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{AbsolutePosition: drop}})
	if !d.imageLine.Visible() || ui.selected.Text != original {
		t.Fatal("missing insertion preview")
	}
	p.DragEnd()
	if d.imageLine.Visible() || !strings.HasPrefix(ui.selected.Text, "![Lake](") || !strings.HasSuffix(ui.selected.Text, "First\n\nLast") || p.block.Start != 0 {
		t.Fatalf("failed to move before paragraph: %q", ui.selected.Text)
	}
	d.undo(false)
	if ui.selected.Text != original {
		t.Fatal("cannot undo move")
	}
	point := center(p)
	last := d.rendered[strings.Index(original, "Last")].view
	drop = center(last).AddXY(0, last.Size().Height/3)
	test.Drag(ui.w.Canvas(), point, drop.X-point.X, drop.Y-point.Y)
	moved := ui.selected.Text
	if !strings.HasPrefix(moved, "First\n\nLast\n\n![Lake](") || len(markdown.Images(moved)) != 1 || p.block.Width != 80 {
		t.Fatalf("failed to move after paragraph: %q", moved)
	}
	test.TapCanvas(ui.w.Canvas(), center(p))
	view, ok := ui.w.Canvas().Focused().(*zoomView)
	if !ok {
		t.Fatalf("viewer did not receive focus, got %T", ui.w.Canvas().Focused())
	}
	view.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if ui.selected.Text != "First\n\nLast" || ui.w.Canvas().Overlays().Top() != nil {
		t.Fatal("Delete did not remove only this picture", ui.selected.Text)
	}
	if _, err := ui.book.Image(path); err != nil {
		t.Fatal("deleting the link removed the original", err)
	}
	d.undo(false)
	if ui.selected.Text != moved {
		t.Fatal("Delete was not undoable")
	}
}

func TestImageDragChangedNote(t *testing.T) {
	ui, p := pictureFixture(t, "First\n\n", "\n\nLast")
	h := p.corners[3]
	h.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: -100}})
	ui.create()
	test.Type(ui.body, "Other")
	h.DragEnd()
	if ui.selected.Text != "Other" {
		t.Fatal("changed a different note")
	}
}

func TestPictureCacheSurvivesLineChanges(t *testing.T) {
	ui, p := pictureFixture(t, "First\n\n", "\n\nLast")
	d := ui.doc
	original := ui.selected.Text
	d.edit(5)
	decodes := 0
	d.background = func(f func()) { decodes++; f() }
	for range 5 {
		ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
		if pictureInNote(t, ui) != p || d.position(p.block.Start) != strings.Index(ui.selected.Text, "![Lake]") {
			t.Fatal("stale preview after Enter")
		}
		ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
	}
	if decodes != 0 || ui.selected.Text != original {
		t.Fatalf("Enter and Backspace reloaded %d previews or changed %q", decodes, ui.selected.Text)
	}
}

func TestDuplicatePictureRows(t *testing.T) {
	ui, p := pictureFixture(t, "", "\n\nAfter")
	s := ui.selected.Text[:p.block.End]
	ui.doc.store(s + "\n\n" + s)
	ui.doc.place(len(ui.selected.Text), true)
	other := ui.doc.rendered[len(s)+2].view.(*notePicture)
	if other == p || other.block.Start == p.block.Start {
		t.Fatal("duplicate links shared a widget")
	}
	dragCorner(t, ui, p, 0, 35)
	if other.block.Width != 80 || p.block.Width != 35 {
		t.Fatal("resized both occurrences")
	}
}

func TestZoomAroundCursor(t *testing.T) {
	ui, p := pictureFixture(t, "", "")
	p.open(fyne.NewPos(p.Size().Width/2, p.Size().Height/2), 25)
	v := ui.w.Canvas().Focused().(*zoomView)
	if v.scale <= 1 || v.out.Disabled() {
		t.Fatal("Ctrl+wheel from note did not zoom")
	}
	v.zoom(1)
	size := v.scroll.Size()
	anchor := fyne.NewPos(size.Width/4, size.Height/2)
	v.zoomAt(2, anchor)
	if math.Abs(float64(v.scroll.Offset.X-anchor.X)) > .1 {
		t.Fatalf("lost pointer anchor %v vs %v", v.scroll.Offset, anchor)
	}
	v.zoomAt(32, anchor)
	if v.scale != 8 || !v.in.Disabled() {
		t.Fatal("zoom limit or controls stale")
	}
	v.zoomAt(.05, anchor)
	if v.scale != 1 || !v.out.Disabled() || !v.scroll.Offset.IsZero() {
		t.Fatal("fit did not reset")
	}
	old := ui.selected.Text
	v.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if ui.selected.Text != old || ui.w.Canvas().Overlays().Top() != nil {
		t.Fatal("escape changed image")
	}
}

func TestPictureMarginAndModifiers(t *testing.T) {
	ui, p := pictureFixture(t, "First\n\n", "\n\n"+strings.Repeat("more rows\n", 80))
	d := ui.doc
	before := ui.selected.Text
	test.Drag(ui.w.Canvas(), center(p).AddXY(-p.Size().Width/2+4, 0), 0, 100)
	if before != ui.selected.Text {
		t.Fatal("dragging beside the picture moved it")
	}
	d.scroll.ScrollToTop()
	ui.body.TypedKey(&fyne.KeyEvent{Name: desktop.KeyControlLeft})
	if d.scroll.Offset.Y != 0 {
		t.Fatal("holding Ctrl for zoom jumped to the caret")
	}
}

func TestDeleteBeforePictureCRLF(t *testing.T) {
	ui, p := pictureFixture(t, "# First\r\n\r\n\r\n", "\r\n\r\nLast")
	d := ui.doc
	src := ui.selected.Text
	d.place(len("# First"), false)
	d.background = func(func()) { t.Fatal("reloaded image") }
	ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if ui.selected.Text != strings.Replace(src, "\r\n", "", 1) || pictureInNote(t, ui) != p {
		t.Fatalf("Delete at CRLF changed %q", ui.selected.Text)
	}
}
