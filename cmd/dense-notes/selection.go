package main

import (
	"image/color"
	"strings"
	"unicode/utf8"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// The native entry owns the selection within a paragraph or cell. For a
// selection across blocks, keep both ends in Markdown byte coordinates and
// leave the other paragraphs mounted until the user actually edits.
type textRange struct{ anchor, caret int }

func (r textRange) bounds() (int, int) {
	return min(r.anchor, r.caret), max(r.anchor, r.caret)
}

func (e *input) selectedBytes() (int, int) {
	offset := e.byteOffset()
	selected := e.Entry.SelectedText()
	if !strings.HasSuffix(e.Text[:offset], selected) || e.anchor > offset && strings.HasPrefix(e.Text[offset:], selected) {
		return offset, offset + len(selected)
	}
	return offset - len(selected), offset
}

// Establish a native selection in either direction. Using one Shift-arrow
// preserves the moving end, even when the two ends are many rows apart.
func (e *input) selectBytes(anchor, caret int) {
	shift := &fyne.KeyEvent{Name: desktop.KeyShiftLeft}
	e.Entry.KeyUp(shift)
	if e.Entry.SelectedText() != "" {
		e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
	}
	e.setCursor(anchor)
	e.anchor = anchor
	e.Entry.KeyDown(shift)
	if !e.shift {
		defer e.Entry.KeyUp(shift)
	}
	if caret > anchor {
		_, n := utf8.DecodeLastRuneInString(e.Text[:caret])
		e.setCursor(caret - n)
		e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	} else if caret < anchor {
		_, n := utf8.DecodeRuneInString(e.Text[caret:])
		e.setCursor(caret + n)
		e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
	}
}

// Redraw range highlights after a line rewraps or an image finishes loading.
type notePageLayout struct{ doc *document }

func (l notePageLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return layout.NewStackLayout().MinSize(objects)
}
func (l notePageLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	d := l.doc
	before := d.column.Size()
	layout.NewStackLayout().Layout(objects, size)
	if d.span != nil && before != d.column.Size() {
		d.drawRange()
	}
}

func (d *document) clearRange() {
	if d.span != nil {
		d.span = nil
		d.highlights.RemoveAll()
	}
}

func (d *document) selectRange(anchor, caret int) {
	start := max(d.from, min(anchor, d.to))
	end := max(d.from, min(caret, d.to))
	if start != anchor || end != caret {
		d.span = &textRange{anchor, caret}
		d.drawRange()
	} else {
		d.clearRange()
	}
	d.selectSource(start-d.from, end-d.from)
}

// Only combine the selected paragraphs into one native editable value when
// an operation needs to replace them. Merely copying keeps every view intact.
func (d *document) editRange() bool {
	r := d.span
	if r == nil {
		return false
	}
	d.clearRange()
	d.expand()
	start, end := r.bounds()
	d.selectSource(start, end)
	return true
}

func (d *document) rangeMarkdown() (plain, source string) {
	e := d.ui.body
	if d.span != nil {
		a, b := d.span.bounds()
		rich := markdown.Inline(d.ui.selected.Text)
		a, b = rich.VisibleOffset(a), rich.VisibleOffset(b)
		return rich.Text[a:b], rich.Selection(a, b)
	}
	plain = e.Entry.SelectedText()
	if d.inline == nil || plain == "" {
		return plain, plain
	}
	start, end := e.selectedBytes()
	source = d.inline.Selection(start, end)
	if d.marker != nil && start == 0 && end == len(e.Text) {
		source = d.ui.selected.Text[d.marker.Start:d.from] + source
	}
	return plain, source
}

func (d *document) copySelection(dest fyne.Clipboard, cut bool) {
	plain, source := d.rangeMarkdown()
	if plain == "" {
		return
	}
	var err error
	if !d.source {
		html, png := markdown.CopyFormatted(source)
		if len(png) > 0 {
			err = d.writeImage(plain, html, png)
		} else {
			err = d.writeHTML(plain, html)
		}
	}
	if d.source || err != nil {
		dest.SetContent(plain)
	}
	if cut {
		d.ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	}
}

func (d *document) selectionAnchor() int {
	if d.span != nil {
		return d.span.anchor
	}
	e := d.ui.body
	anchor := e.byteOffset()
	if e.shift || e.Entry.SelectedText() != "" {
		anchor = e.anchor
	}
	if d.inline != nil {
		anchor = d.inline.SourceOffset(anchor)
	}
	return d.from + anchor
}

func (d *document) selectKey(key *fyne.KeyEvent) bool {
	e := d.ui.body
	switch key.Name {
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown, fyne.KeyHome, fyne.KeyEnd, fyne.KeyPageUp, fyne.KeyPageDown:
	default:
		return false
	}
	if d.source || d.cell != nil {
		return false
	}
	if !e.shift {
		if d.span == nil {
			return false
		}
		start, end := d.span.bounds()
		switch key.Name {
		case fyne.KeyLeft:
			d.place(start, false)
			return true
		case fyne.KeyRight:
			d.place(end, false)
			return true
		}
		d.clearRange()
		return false
	}
	anchor := d.selectionAnchor()
	if d.span != nil && (d.span.caret < d.from || d.span.caret > d.to) {
		d.place(d.span.caret, false)
	}
	caret := e.byteOffset()
	e.shift = false
	e.selectBytes(caret, caret)
	if !d.crossBlock(key.Name) {
		e.Entry.TypedKey(key)
	}
	e.shift = true
	d.selectRange(anchor, d.cursor())
	return true
}

// Entry's own scroll content receives drags before the entry on unstyled
// lines. Route drags through the same adapter for plain and styled text.
type textDragArea struct {
	widget.BaseWidget
	entry *input
}

func (a *textDragArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}
func (a *textDragArea) Dragged(ev *fyne.DragEvent) { a.entry.Dragged(ev) }
func (a *textDragArea) DragEnd()                   { a.entry.DragEnd() }

func (b *richBlock) Dragged(ev *fyne.DragEvent) { b.doc.dragText(b, ev) }
func (b *richBlock) DragEnd()                   { b.doc.finishDrag() }

func (e *input) Dragged(ev *fyne.DragEvent) {
	if e.doc == nil {
		e.Entry.Dragged(ev)
		return
	}
	e.doc.dragText(e, ev)
}

func (e *input) DragEnd() {
	if e.doc == nil {
		e.Entry.DragEnd()
		return
	}
	e.doc.finishDrag()
}

func (d *document) finishDrag() {
	d.dragAnchor = nil
	d.ui.focusBody()
}

func (e *input) pointerOffset(p fyne.Position) int {
	if e.live != nil && e.live.active() {
		return e.live.at(p)
	}
	e.Entry.MouseDown(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: p}, Button: desktop.MouseButtonPrimary})
	return e.byteOffset()
}

func (d *document) dragText(obj fyne.CanvasObject, ev *fyne.DragEvent) {
	e := d.ui.body
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	point := ev.AbsolutePosition
	start := ev.Position.Subtract(ev.Dragged)
	// Some drivers supply only a local origin and a delta.
	if point.IsZero() {
		start = ev.Position
		point = position(obj).Add(start).Add(ev.Dragged)
	}
	if d.dragAnchor == nil {
		var anchor int
		if b, ok := obj.(*richBlock); ok {
			offset := b.at(start)
			if b.editCell != nil {
				b.editCell(offset)
			} else {
				d.place(d.position(offset), false)
			}
			anchor = e.byteOffset()
		} else {
			anchor = e.pointerOffset(start)
		}
		if d.cell == nil {
			if d.inline != nil {
				anchor = d.inline.SourceOffset(anchor)
			}
			anchor += d.from
		}
		d.dragAnchor = &anchor
		d.ui.focusBody()
	}
	top := position(d.scroll).Y
	if y := point.Y - top; y < 0 || y > d.scroll.Size().Height {
		d.scroll.ScrollToOffset(fyne.NewPos(0, d.scroll.Offset.Y+min(0, y)+max(0, y-d.scroll.Size().Height)))
	}
	local := point.Subtract(position(e))
	if d.cell != nil {
		e.selectBytes(*d.dragAnchor, e.pointerOffset(local))
		return
	}
	var caret int
	if !d.source && (local.Y < 0 || local.Y > e.Size().Height) {
		caret = d.pointInPage(point)
	} else {
		caret = e.pointerOffset(local)
		if d.inline != nil {
			caret = d.inline.SourceOffset(caret)
		}
		caret += d.from
	}
	d.selectRange(*d.dragAnchor, caret)
}

// The view may include indentation, list markers or a background. Accumulate
// local offsets to avoid searching the entire window once per selected row.
func blockLabel(obj fyne.CanvasObject) (*richBlock, fyne.Position) {
	switch v := obj.(type) {
	case *richBlock:
		return v, v.Position()
	case *clickArea:
		label, offset := blockLabel(v.content)
		return label, v.Position().Add(offset)
	case *fyne.Container:
		for _, child := range v.Objects {
			if r, offset := blockLabel(child); r != nil {
				return r, v.Position().Add(offset)
			}
		}
	}
	return nil, fyne.Position{}
}

func (d *document) pointInPage(point fyne.Position) int {
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	local := point.Subtract(position(d.column))
	y := local.Y
	if y < 0 {
		return 0
	}
	if y >= d.column.Size().Height {
		return len(d.ui.selected.Text)
	}
	for _, obj := range d.column.Objects {
		if area, ok := obj.(*clickArea); ok && area.blankAt != nil {
			if dy := y - area.Position().Y; dy >= 0 && dy < area.Size().Height {
				return d.position(area.blankAt(dy))
			}
		}
	}
	before := point.Y < position(d.ui.body).Y
	best := float32(1e30)
	var nearest renderedBlock
	for _, row := range d.rendered {
		top := row.view.Position().Y
		if (top < d.activeRow.Position().Y) != before {
			continue
		}
		distance := max(0, top-y, y-top-row.view.Size().Height)
		if distance < best {
			nearest, best = row, distance
		}
	}
	if nearest.view == nil {
		if before {
			return d.from
		}
		return d.to
	}
	if b, offset := blockLabel(nearest.view); b != nil {
		return d.position(b.at(local.Subtract(offset)))
	}
	if y < nearest.view.Position().Y+nearest.view.Size().Height/2 {
		return d.position(nearest.block.Start)
	}
	return d.position(nearest.block.End)
}

func (d *document) drawRange() {
	start, end := d.span.bounds()
	d.highlights.Objects = d.highlights.Objects[:0]
	for _, row := range d.rendered {
		a, b := d.position(row.block.Start), d.position(row.block.End)
		if a >= end || b <= start {
			continue
		}
		label, base := blockLabel(row.view)
		if label == nil {
			d.highlights.Objects = append(d.highlights.Objects, selectionRect(row.view.Position(), row.view.Size()))
			continue
		}
		label.glyphs(func(g glyphRun) bool {
			g.start, g.end = d.position(g.start), d.position(g.end)
			if g.start < end && g.end > start {
				x := g.x(start)
				size := fyne.NewSize(g.x(end)-x, g.text.Size().Height)
				d.highlights.Objects = append(d.highlights.Objects, selectionRect(base.AddXY(x, g.pos.Y), size))
			}
			return true
		})
	}
	d.highlights.Refresh()
}

func selectionRect(pos fyne.Position, size fyne.Size) *canvas.Rectangle {
	rect := canvas.NewRectangle(color.NRGBA{R: 8, G: 109, B: 214, A: 57})
	rect.Move(pos)
	rect.Resize(size)
	return rect
}
