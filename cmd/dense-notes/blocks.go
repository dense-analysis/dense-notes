package main

import (
	"image/color"
	"math"
	"net/url"
	"sort"
	"strings"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func segments(runs []markdown.Run, level int, checked bool) []widget.RichTextSegment {
	out := make([]widget.RichTextSegment, 0, len(runs))
	for _, run := range runs {
		style := widget.RichTextStyleInline
		if run.Code {
			style = widget.RichTextStyleCodeInline
		}
		if level == 1 {
			style.SizeName = theme.SizeNameHeadingText
		}
		if level == 2 {
			style.SizeName = theme.SizeNameSubHeadingText
		}
		style.TextStyle.Bold = run.Bold || level > 0
		style.TextStyle.Italic = run.Italic
		style.TextStyle.Strikethrough = checked || run.Strike
		if run.URL != "" {
			link, err := url.Parse(run.URL)
			if err == nil {
				out = append(out, &widget.HyperlinkSegment{Text: run.Text, URL: link, TextStyle: style.TextStyle, SizeName: style.SizeName})
				continue
			}
		}
		out = append(out, &widget.TextSegment{Text: run.Text, Style: style})
	}
	return out
}

// Use the rendered glyph positions, including wrapping, font changes and
// table alignment. A displayed character can follow hidden Markdown syntax.
type richBlock struct {
	widget.RichText
	runs          []markdown.Run
	renderer      fyne.WidgetRenderer
	doc           *document
	editCell      func(int)
	fallback, end int
}

func (b *richBlock) CreateRenderer() fyne.WidgetRenderer {
	b.renderer = b.RichText.CreateRenderer()
	return b.renderer
}

func (b *richBlock) Cursor() desktop.Cursor { return desktop.TextCursor }
func (b *richBlock) Tapped(e *fyne.PointEvent) {
	offset := b.at(e.Position)
	if b.editCell != nil {
		b.editCell(offset)
	} else {
		b.doc.edit(offset)
	}
}

func (b *richBlock) TappedSecondary(e *fyne.PointEvent) {
	b.Tapped(e)
	b.doc.ui.body.TappedSecondary(e)
}

func (b *richBlock) at(p fyne.Position) int {
	nearest := math.Inf(1)
	hit := b.fallback
	runIndex, used := 0, 0
	for _, obj := range b.renderer.Objects() {
		pos := obj.Position()
		var str string
		var size float32
		var style fyne.TextStyle
		switch text := obj.(type) {
		case *canvas.Text:
			str, size, style = text.Text, text.TextSize, text.TextStyle
		case *fyne.Container:
			for _, part := range text.Objects {
				switch label := part.(type) {
				case *canvas.Text:
					str, size, style = label.Text, label.TextSize, label.TextStyle
					pos = pos.Add(label.Position())
				case *widget.Hyperlink:
					str, size, style = label.Text, theme.TextSize(), label.TextStyle
				}
			}
		}
		if str == "" {
			continue
		}
		for runIndex < len(b.runs) && (used >= len(b.runs[runIndex].Text) || !strings.Contains(b.runs[runIndex].Text[used:], str)) {
			runIndex++
			used = 0
		}
		if runIndex >= len(b.runs) {
			break
		}
		run := b.runs[runIndex]
		if skip := strings.Index(run.Text[used:], str); skip >= 0 {
			used += skip
		}
		x, y := p.X-pos.X, p.Y-pos.Y
		dx := max(0, -x, x-obj.Size().Width)
		dy := max(0, -y, y-obj.Size().Height)
		dist := float64(dx) + float64(dy)*10000
		if dist < nearest {
			nearest = dist
			hit = run.Start + used + byteAt(str, x, size, style)
			if dist == 0 {
				break
			}
		}
		used += len(str)
	}
	return min(hit, b.end)
}

// Find the closest caret boundary rather than rounding by average glyph width.
func byteAt(text string, x, size float32, style fyne.TextStyle) int {
	chars := []rune(text)
	width := func(n int) float32 { return fyne.MeasureText(string(chars[:n]), size, style).Width }
	n := sort.Search(len(chars), func(i int) bool { return width(i+1) > x })
	if n < len(chars) && x > (width(n)+width(n+1))/2 {
		n++
	}
	return len(string(chars[:n]))
}

func (d *document) rich(block markdown.Block, runs []markdown.Run) *richBlock {
	r := &richBlock{runs: runs, doc: d, fallback: block.Start, end: block.End}
	r.Segments = segments(runs, block.Level, block.Checked)
	if len(runs) == 0 {
		r.Segments = []widget.RichTextSegment{&widget.TextSegment{Text: " ", Style: widget.RichTextStyleInline}}
	}
	r.Scroll = container.ScrollNone
	r.Wrapping = fyne.TextWrapWord
	r.ExtendBaseWidget(r)
	return r
}

func (d *document) table(b markdown.Block) fyne.CanvasObject {
	if len(b.Rows) == 0 || len(b.Rows[0]) == 0 {
		return d.rich(b, nil)
	}
	grid := container.NewVBox()
	var active *tableCell
	if d.cell != nil && b.Start == d.from {
		active = d.cell
	}
	model := markdown.ReadTable(d.ui.selected.Text[b.Start:b.End])
	for i, row := range b.Rows {
		line := container.NewGridWithColumns(len(b.Rows[0]))
		grid.Add(line)
		for j, runs := range row {
			if active != nil && i == active.row && j == active.col {
				bg := canvas.NewRectangle(color.White)
				bg.StrokeColor, bg.StrokeWidth = blue, 2
				line.Add(container.NewStack(bg, minimum(110, 32, inset(2, 2, 2, 2, d.active))))
				continue
			}
			align := fyne.TextAlignLeading
			if j < len(b.Align) {
				switch b.Align[j] {
				case "right":
					align = fyne.TextAlignTrailing
				case "center":
					align = fyne.TextAlignCenter
				}
			}
			cell := d.rich(b, runs)
			if model != nil && i < len(model.Cells) && j < len(model.Cells[i]) {
				cell.fallback = b.Start + model.CellOffset(i, j)
				cell.editCell = func(offset int) {
					d.enterCell(d.position(b.Start), i, j, max(0, offset-cell.fallback))
				}
			}
			for _, seg := range cell.Segments {
				switch s := seg.(type) {
				case *widget.TextSegment:
					s.Style.Alignment = align
					s.Style.TextStyle.Bold = s.Style.TextStyle.Bold || i == 0
				case *widget.HyperlinkSegment:
					s.Alignment = align
				}
			}
			bg := canvas.NewRectangle(color.White)
			if i == 0 {
				bg.FillColor = subtle
			}
			line.Add(container.NewStack(bg, minimum(110, 32, inset(1, 1, 3, 3, cell))))
		}
	}
	scroll := container.NewHScroll(container.NewStack(canvas.NewRectangle(divider), inset(1, 1, 1, 1, grid)))
	if active != nil {
		active.scroll = scroll
	}
	return d.withPageWheel(scroll, scroll)
}

func (d *document) taskRow(block markdown.Block, label fyne.CanvasObject) fyne.CanvasObject {
	check := widget.NewCheck("", nil)
	check.SetChecked(block.Checked)
	check.OnChanged = func(checked bool) {
		d.toggle(block.Offset, checked)
		// Refresh only this label. Keep the underlying runs unchanged so
		// unchecking still shows any explicit Markdown strikethrough.
		if text, ok := label.(*richBlock); ok {
			text.Segments = segments(text.runs, block.Level, checked)
			text.Refresh()
		}
	}
	row := container.NewBorder(nil, nil, container.NewVBox(check), nil, label)
	return inset(0, 0, 18*float32(block.Depth), 0, row)
}

func (d *document) itemRow(block markdown.Block, label fyne.CanvasObject) fyne.CanvasObject {
	row := container.NewBorder(nil, nil, container.NewVBox(widget.NewLabel(block.Marker)), nil, label)
	return inset(1, 3, 18*float32(block.Depth), 0, row)
}

func (d *document) renderBlock(block markdown.Block) fyne.CanvasObject {
	var content fyne.CanvasObject
	top, bottom := float32(1), float32(3)
	switch block.Kind {
	case "image", "mermaid":
		return d.newPicture(block)
	case "heading":
		top = 9
		content = d.rich(block, block.Runs)
	case "table":
		content = d.table(block)
		bottom = 9
	case "rule":
		content = inset(5, 5, 0, 0, widget.NewSeparator())
	case "code":
		content = container.NewStack(canvas.NewRectangle(subtle), container.NewPadded(d.rich(block, block.Runs)))
	case "task":
		content = d.taskRow(block, d.rich(block, block.Runs))
		top, bottom, block.Depth = 0, 0, 0
	case "item":
		return d.itemRow(block, d.rich(block, block.Runs))
	case "quote":
		line := canvas.NewRectangle(divider)
		line.SetMinSize(fyne.NewSize(3, 0))
		content = container.NewBorder(nil, nil, line, nil, d.rich(block, block.Runs))
	default:
		content = d.rich(block, block.Runs)
	}
	area := &clickArea{content: inset(top, bottom, 18*float32(block.Depth), 0, content), click: func(fyne.Position) { d.edit(block.Start) }}
	area.ExtendBaseWidget(area)
	return area
}
