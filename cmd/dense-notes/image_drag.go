package main

import (
	"image/color"
	"math"
	"time"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Put handles on the actual bitmap, not the edges of the full-width row.
// Their hit areas extend inward so a 100% picture stays easy to resize.
type pictureCorner struct {
	widget.BaseWidget
	p    *notePicture
	x, y float32
	dot  *canvas.Circle
}

func (p *notePicture) addCorners() {
	for _, y := range []float32{-1, 1} {
		for _, x := range []float32{-1, 1} {
			h := &pictureCorner{p: p, x: x, y: y, dot: canvas.NewCircle(color.White)}
			h.dot.StrokeColor, h.dot.StrokeWidth = colors.accent, 2
			h.dot.Hide()
			h.ExtendBaseWidget(h)
			p.corners = append(p.corners, h)
		}
	}
}

func (h *pictureCorner) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewCenter(minimum(10, 10, h.dot)))
}

func (h *pictureCorner) Cursor() desktop.Cursor {
	if h.x == h.y {
		return desktop.NWSEResizeCursor
	}
	return desktop.NESWResizeCursor
}

func (h *pictureCorner) Dragged(e *fyne.DragEvent) { h.p.dragPicture(e, h) }
func (h *pictureCorner) DragEnd()                  { h.p.DragEnd() }

func (p *notePicture) width() int {
	if p.drag != nil && p.drag.corner != nil {
		return p.drag.width
	}
	return p.block.Width
}

type pictureRenderer struct {
	p       *notePicture
	objects []fyne.CanvasObject
}

func (l *pictureRenderer) MinSize() fyne.Size           { return l.p.MinSize() }
func (l *pictureRenderer) Objects() []fyne.CanvasObject { return l.objects }
func (l *pictureRenderer) Destroy()                     {}

// Refreshing a parent scroll view must not invalidate every image texture.
// The image itself refreshes on decode and when its display size changes.
func (l *pictureRenderer) Refresh() { l.Layout(l.p.Size()) }

func (l *pictureRenderer) Layout(row fyne.Size) {
	p := l.p
	p.status.Resize(row)
	if p.picture.Image == nil {
		return
	}
	b := p.picture.Image.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	scale := min(row.Width*float32(p.width())/100/w, row.Height/h)
	size := fyne.NewSize(w*scale, h*scale)
	at := fyne.NewPos((row.Width-size.Width)/2, (row.Height-size.Height)/2)
	p.picture.Move(at)
	p.picture.Resize(size)
	grip := min(float32(20), size.Width/3, size.Height/3)
	for _, c := range p.corners {
		c.Resize(fyne.NewSquareSize(grip))
		c.Move(at.AddXY((c.x+1)*(size.Width-grip)/2, (c.y+1)*(size.Height-grip)/2))
	}
}

func (p *notePicture) CreateRenderer() fyne.WidgetRenderer {
	objects := []fyne.CanvasObject{p.picture, p.status}
	for _, h := range p.corners {
		objects = append(objects, h)
	}
	return &pictureRenderer{p, objects}
}

func (p *notePicture) contains(pos fyne.Position) bool {
	local := pos.Subtract(p.picture.Position())
	size := p.picture.Size()
	return local.X >= 0 && local.X < size.Width && local.Y >= 0 && local.Y < size.Height
}

func (p *notePicture) Cursor() desktop.Cursor           { return desktop.PointerCursor }
func (p *notePicture) MouseIn(e *desktop.MouseEvent)    { p.MouseMoved(e) }
func (p *notePicture) MouseMoved(e *desktop.MouseEvent) { p.handles(p.contains(e.Position)) }
func (p *notePicture) MouseOut()                        { p.handles(false) }
func (p *notePicture) handles(show bool) {
	if p.hover == show {
		return
	}
	p.hover = show
	for _, h := range p.corners {
		if show {
			h.dot.Show()
		} else {
			h.dot.Hide()
		}
	}
}

// A drag only previews the new geometry. Releasing applies one Markdown
// edit and one undo record. Losing the note or pressing Escape cancels it.
type pictureDrag struct {
	id, text     string
	start, width int
	corner       *pictureCorner
	delta        fyne.Delta
	point        fyne.Position
	target       int
	line         *canvas.Rectangle
	tick         *time.Timer
	previousKey  func(*fyne.KeyEvent)
}

func (p *notePicture) Dragged(e *fyne.DragEvent) { p.dragPicture(e, nil) }

func (p *notePicture) dragPicture(e *fyne.DragEvent, corner *pictureCorner) {
	d := p.view.editor
	if d == nil || p.cancelled {
		return
	}
	c := d.ui.w.Canvas()
	if p.drag == nil {
		if p.block.Kind != "image" || p.picture.Image == nil || d.rendered[p.block.Start].view != p ||
			d.source || c.Overlays().Top() != nil {
			return
		}
		if corner == nil && (e.Dragged.DX != 0 || e.Dragged.DY != 0) {
			start := e.Position
			if !e.AbsolutePosition.IsZero() {
				start = start.AddXY(-e.Dragged.DX, -e.Dragged.DY)
			}
			if !p.contains(start) {
				p.cancelled = true
				return
			}
		}
		g := &pictureDrag{id: d.ui.selected.ID, text: d.ui.selected.Text, start: d.position(p.block.Start),
			width: p.block.Width, corner: corner, target: -1, previousKey: c.OnTypedKey()}
		p.drag = g
		if corner == nil {
			g.line = d.imageLine
		}
		c.SetOnTypedKey(func(k *fyne.KeyEvent) {
			if k.Name == fyne.KeyEscape {
				p.cancelled = true
				p.finishDrag(false)
			} else if g.previousKey != nil {
				g.previousKey(k)
			}
		})
	}
	g := p.drag
	g.delta.DX += e.Dragged.DX
	g.delta.DY += e.Dragged.DY
	if g.corner != nil {
		p.previewWidth(g)
		return
	}
	g.point = e.AbsolutePosition
	if g.point.IsZero() {
		g.point = fyne.CurrentApp().Driver().AbsolutePositionForObject(p).Add(e.Position).AddXY(g.delta.DX, g.delta.DY)
	}
	p.moveTarget(g)
}

func (p *notePicture) previewWidth(g *pictureDrag) {
	// A centered image moves both side edges. Vertical drags also work
	// for tall pictures where the user may not move horizontally at all.
	bounds := p.picture.Image.Bounds()
	dx, dy := g.delta.DX*g.corner.x, g.delta.DY*g.corner.y
	change := dx * 2
	if math.Abs(float64(dy)) > math.Abs(float64(dx)) {
		change = dy * float32(bounds.Dx()) / float32(bounds.Dy())
	}
	w := p.Size().Width
	if w <= 0 {
		return
	}
	width := p.block.Width + int(math.Round(float64(100*change/w)))
	minimum := min(p.block.Width, int(math.Ceil(float64(4800/w))))
	width = max(minimum, min(100, width))
	if width != g.width {
		g.width = width
		p.handles(true)
		p.view.scroll.Refresh()
	}
}

// Use the real rendered rows, including the active field whose size and
// source length can have changed since the other blocks were rendered.
func (p *notePicture) moveTarget(g *pictureDrag) {
	d := p.view.editor
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	top, size := position(d.scroll), d.scroll.Size()
	pos := g.point.Subtract(top)
	if pos.X < 0 || pos.X >= size.Width || pos.Y < 0 || pos.Y >= size.Height {
		g.line.Hide()
		g.target = -1
		return
	}
	col := position(d.column)
	y := g.point.Y - col.Y
	best := float32(math.MaxFloat32)
	var edge float32
	consider := func(view fyne.CanvasObject, start, end int) {
		lo := view.Position().Y
		hi := lo + view.Size().Height
		for _, v := range []struct {
			y      float32
			offset int
		}{{lo, start}, {hi, end}} {
			dist := float32(math.Abs(float64(y - v.y)))
			if dist < best {
				best, edge, g.target = dist, v.y, v.offset
			}
		}
	}
	for _, row := range d.rendered {
		consider(row.view, d.position(row.block.Start), d.position(row.block.End))
	}
	start := d.from
	if d.marker != nil {
		start = d.marker.Start
	}
	consider(d.activeRow, start, d.to)
	g.line.Move(d.column.Position().AddXY(0, edge-1))
	g.line.Resize(fyne.NewSize(d.column.Size().Width, 3))
	g.line.Show()
	// Keep scrolling if the pointer rests at the edge of a long note.
	if g.tick == nil && (pos.Y < 32 || pos.Y > size.Height-32) {
		step := float32(14)
		if pos.Y < 32 {
			step = -step
		}
		g.tick = time.AfterFunc(30*time.Millisecond, func() {
			fyne.Do(func() {
				if p.drag != g {
					return
				}
				g.tick = nil
				if g.target < 0 || d.ui.w.Canvas().Overlays().Top() != nil || d.ui.selected.ID != g.id || d.ui.selected.Text != g.text {
					return
				}
				at := g.point.Y - position(d.scroll).Y
				if step < 0 && at >= 32 || step > 0 && at <= d.scroll.Size().Height-32 {
					return
				}
				old := d.scroll.Offset
				d.scroll.ScrollToOffset(old.AddXY(0, step))
				if d.scroll.Offset != old {
					p.moveTarget(g)
				}
			})
		})
	}
}

func (p *notePicture) DragEnd() { p.cancelled = false; p.finishDrag(true) }

func (p *notePicture) finishDrag(commit bool) {
	g := p.drag
	if g == nil {
		return
	}
	p.drag = nil
	d := p.view.editor
	c := d.ui.w.Canvas()
	c.SetOnTypedKey(g.previousKey)
	if g.tick != nil {
		g.tick.Stop()
	}
	if g.line != nil {
		g.line.Hide()
	}
	p.handles(false)
	if commit && !d.source && d.ui.selected.ID == g.id && d.ui.selected.Text == g.text &&
		d.rendered[p.block.Start].view == p && c.Overlays().Top() == nil {
		var edit markdown.Edit
		if g.corner != nil && g.width != p.block.Width {
			edit = markdown.ResizeImage(g.text, g.start, g.width)
		} else if g.corner == nil && g.target >= 0 {
			edit = markdown.MoveImage(g.text, g.start, g.target)
		}
		if edit.Text != "" && edit.Text != g.text {
			d.changePicture(edit.Text, edit.Start)
			return
		}
	}
	if g.corner != nil {
		d.scroll.Refresh()
	}
}
