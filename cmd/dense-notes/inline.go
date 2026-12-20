package main

import (
	"image/color"
	"strings"
	"unicode/utf8"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Entry owns the visible text, focus, keyboard, clipboard and selection.
// Fyne's Entry supports only one font style. For mixed text, draw its value
// with the same native RichText segments as the surrounding paragraphs.
type liveRenderer struct {
	fyne.WidgetRenderer
	entry     *input
	label     *styledLabel
	cursor    *canvas.Rectangle
	highlight *fyne.Container
	value     *markdown.Rich
	styled    bool
	checked   bool
	pieces    []glyphRun
}

type styledLabel struct {
	widget.RichText
	renderer fyne.WidgetRenderer
}

func (l *styledLabel) CreateRenderer() fyne.WidgetRenderer {
	l.renderer = l.RichText.CreateRenderer()
	return l.renderer
}

func newLiveRenderer(e *input, base fyne.WidgetRenderer) *liveRenderer {
	label := &styledLabel{}
	label.ExtendBaseWidget(label)
	label.Scroll = container.ScrollNone
	label.Wrapping = fyne.TextWrapWord
	return &liveRenderer{WidgetRenderer: base, entry: e, label: label, cursor: canvas.NewRectangle(blue), highlight: container.NewWithoutLayout()}
}

func (r *liveRenderer) active() bool {
	return r.styled && r.value != nil && r.value.Text == r.entry.Text
}

func (r *liveRenderer) Objects() []fyne.CanvasObject {
	if r.active() {
		return []fyne.CanvasObject{r.label, r.highlight, r.cursor}
	}
	return r.WidgetRenderer.Objects()
}

func (r *liveRenderer) Layout(size fyne.Size) {
	r.WidgetRenderer.Layout(size)
	r.update(size)
}

func (r *liveRenderer) Refresh() {
	r.WidgetRenderer.Refresh()
	r.update(r.entry.Size())
}

func (r *liveRenderer) update(size fyne.Size) {
	r.entry.live = r
	e := r.entry
	d := e.doc
	rich := d.inline
	checked := d.marker != nil && d.marker.Checked
	if r.value != rich || r.checked != checked {
		r.value = rich
		r.checked = checked
		r.pieces = r.pieces[:0]
		r.styled = false
		if rich != nil && rich.Text != "" {
			level := 0
			if d.marker != nil {
				level = d.marker.Level
			}
			if d.cell != nil && d.cell.row == 0 {
				level = 3
			}
			for _, run := range rich.Runs {
				if checked || level != 0 || run.Bold || run.Italic || run.Strike || run.Code {
					r.styled = true
					break
				}
			}
			if r.styled {
				r.label.Segments = segments(rich.Runs, level, checked)
				r.label.Refresh()
			}
		}
	}
	if !r.active() || size.Width <= 0 {
		return
	}
	r.label.Resize(size)
	r.highlight.Resize(size)
	r.measure()
	r.selection()
}

// Native layout can split any styled run when it wraps. Derive both caret
// and pointer coordinates from the laid-out glyphs, including code padding.
type glyphRun struct {
	text       *canvas.Text
	pos        fyne.Position
	start, end int
}

func (g glyphRun) x(offset int) float32 {
	n := min(len(g.text.Text), max(0, offset-g.start))
	return g.pos.X + fyne.MeasureText(g.text.Text[:n], g.text.TextSize, g.text.TextStyle).Width
}

func (r *liveRenderer) measure() {
	if r.label.renderer == nil {
		return
	}
	r.pieces = r.pieces[:0]
	start := 0
	for _, obj := range r.label.renderer.Objects() {
		pos := obj.Position()
		txt, ok := obj.(*canvas.Text)
		if !ok {
			if group, ok := obj.(*fyne.Container); ok {
				for _, child := range group.Objects {
					if t, ok := child.(*canvas.Text); ok {
						txt = t
						pos = pos.Add(t.Position())
						break
					}
				}
			}
		}
		if txt == nil {
			continue
		}
		if start < len(r.value.Text) && r.value.Text[start] == '\n' {
			start++
		}
		skip := strings.Index(r.value.Text[start:], txt.Text)
		if skip < 0 {
			continue
		}
		start += skip
		end := start + len(txt.Text)
		r.pieces = append(r.pieces, glyphRun{txt, pos, start, end})
		start = end
	}
}

func (r *liveRenderer) selection() {
	r.highlight.Objects = nil
	r.cursor.Hide()
	e := r.entry
	if !e.focused || len(r.pieces) == 0 {
		return
	}
	offset := e.byteOffset()
	caret := r.pieces[0]
	for _, g := range r.pieces {
		if g.start > offset {
			break
		}
		caret = g
	}
	r.cursor.Move(fyne.NewPos(caret.x(offset)-1, caret.pos.Y))
	r.cursor.Resize(fyne.NewSize(2, caret.text.Size().Height))
	r.cursor.Show()
	selected := e.SelectedText()
	if selected == "" {
		return
	}
	from, to := offset-len(selected), offset
	if !strings.HasSuffix(e.Text[:offset], selected) || e.anchor > offset && strings.HasPrefix(e.Text[offset:], selected) {
		from, to = offset, offset+len(selected)
	}
	for _, g := range r.pieces {
		if g.end <= from || g.start >= to {
			continue
		}
		rect := canvas.NewRectangle(color.NRGBA{R: 8, G: 109, B: 214, A: 57})
		rect.Move(fyne.NewPos(g.x(from), g.pos.Y))
		rect.Resize(fyne.NewSize(g.x(to)-g.x(from), g.text.Size().Height))
		r.highlight.Objects = append(r.highlight.Objects, rect)
	}
	r.highlight.Refresh()
}

func (r *liveRenderer) at(p fyne.Position) int {
	best := float32(1e30)
	offset := 0
	for _, g := range r.pieces {
		dx := max(0, g.pos.X-p.X, p.X-g.pos.X-g.text.Size().Width)
		dy := max(0, g.pos.Y-p.Y, p.Y-g.pos.Y-g.text.Size().Height)
		if distance := dy*10000 + dx; distance < best {
			best = distance
			offset = g.start + byteAt(g.text.Text, p.X-g.pos.X, g.text.TextSize, g.text.TextStyle)
		}
	}
	return offset
}

func (e *input) CursorPosition() fyne.Position {
	if e.live != nil && e.live.active() {
		return e.live.cursor.Position()
	}
	return e.Entry.CursorPosition()
}

// Translate pointer events into the corresponding position in Entry's
// single-style layout so native dragging and Shift-click retain their anchor.
func (e *input) entryPoint(p fyne.Position) fyne.Position {
	row, col := e.CursorRow, e.CursorColumn
	e.locate(e.live.at(p))
	pos := e.Entry.CursorPosition().AddXY(1, 8)
	e.CursorRow, e.CursorColumn = row, col
	return pos
}

func (e *input) MouseDown(event *desktop.MouseEvent) {
	if e.doc != nil {
		e.doc.heading = nil
	}
	if e.live == nil || !e.live.active() {
		e.Entry.MouseDown(event)
		return
	}
	m := *event
	m.Position = e.entryPoint(m.Position).Add(e.inner.Position())
	e.Entry.MouseDown(&m)
	if !e.shift {
		e.anchor = e.byteOffset()
	}
	e.Refresh()
}

func (e *input) Dragged(event *fyne.DragEvent) {
	if e.live == nil || !e.live.active() {
		e.Entry.Dragged(event)
		return
	}
	m := *event
	start := e.entryPoint(m.Position.Subtract(m.Dragged))
	m.Position = e.entryPoint(m.Position)
	m.Dragged = fyne.NewDelta(m.Position.X-start.X, m.Position.Y-start.Y)
	e.Entry.Dragged(&m)
	e.Refresh()
}

// Fyne can split a single row into several glyph runs with different
// fonts. Ignore empty runs at style boundaries when counting rows.
type styledLine struct{ start, end int }

func (e *input) styledLines() []styledLine {
	if e.live == nil || !e.live.active() {
		return nil
	}
	var lines []styledLine
	var bottom float32
	for _, g := range e.live.pieces {
		if g.start == g.end {
			continue
		}
		if len(lines) == 0 || g.pos.Y+g.text.Size().Height/2 >= bottom {
			if n := len(lines); n > 0 && lines[n-1].end == g.start {
				// At a hard wrap the boundary caret starts the next line.
				_, size := utf8.DecodeLastRuneInString(e.Text[:g.start])
				lines[n-1].end -= size
			}
			start := g.start
			if len(lines) == 0 {
				start = 0
			}
			lines = append(lines, styledLine{start: start})
		}
		bottom = max(bottom, g.pos.Y+g.text.Size().Height)
		lines[len(lines)-1].end = g.end
	}
	return lines
}
