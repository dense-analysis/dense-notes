package main

import (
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
	shiftClick    bool
}

func (b *richBlock) CreateRenderer() fyne.WidgetRenderer {
	b.renderer = b.RichText.CreateRenderer()
	return b.renderer
}

func (b *richBlock) Cursor() desktop.Cursor { return desktop.TextCursor }
func (b *richBlock) MouseDown(event *desktop.MouseEvent) {
	b.shiftClick = event.Modifier&fyne.KeyModifierShift != 0
}
func (b *richBlock) MouseUp(*desktop.MouseEvent) {}
func (b *richBlock) Tapped(e *fyne.PointEvent) {
	offset := b.at(e.Position)
	if b.editCell != nil {
		b.editCell(offset)
	} else if b.shiftClick && b.doc.cell == nil {
		d := b.doc
		d.selectRange(d.selectionAnchor(), d.position(offset))
		d.ui.focusBody()
	} else {
		b.doc.edit(offset)
	}
}

func (b *richBlock) TappedSecondary(e *fyne.PointEvent) {
	if b.doc.span == nil {
		b.Tapped(e)
	}
	b.doc.ui.body.TappedSecondary(e)
}

func (b *richBlock) at(p fyne.Position) int {
	nearest := math.Inf(1)
	hit := b.fallback
	b.glyphs(func(g glyphRun) bool {
		x, y := p.X-g.pos.X, p.Y-g.pos.Y
		dx := max(0, -x, x-g.text.Size().Width)
		dy := max(0, -y, y-g.text.Size().Height)
		dist := float64(dx) + float64(dy)*10000
		if dist < nearest {
			nearest = dist
			hit = g.start + byteAt(g.text.Text, x, g.text.TextSize, g.text.TextStyle)
		}
		return dist != 0
	})
	return min(hit, b.end)
}

func (b *richBlock) glyphs(visit func(glyphRun) bool) {
	runIndex, used := 0, 0
	for _, obj := range b.renderer.Objects() {
		pos := obj.Position()
		g, ok := obj.(*canvas.Text)
		if !ok {
			if group, ok := obj.(*fyne.Container); ok {
				for _, child := range group.Objects {
					switch label := child.(type) {
					case *canvas.Text:
						g = label
						pos = pos.Add(g.Position())
					case *widget.Hyperlink:
						g = canvas.NewText(label.Text, colors.link)
						g.TextSize, g.TextStyle = theme.TextSize(), label.TextStyle
						g.Resize(obj.Size())
					}
				}
			}
		}
		if g == nil {
			continue
		}
		str := g.Text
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
		start := run.Start + used
		if !visit(glyphRun{g, pos, start, start + len(str)}) {
			return
		}
		used += len(str)
	}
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

// The editor and version history render the same blocks. A snapshot owns
// its scroll position and image queue. Only a live document binds edits.
type blockView struct {
	editor     *document
	ui         *notesWindow
	scroll     *container.Scroll
	column     *fyne.Container
	previewing bool
	background func(func())
}

func (v *blockView) rich(block markdown.Block, runs []markdown.Run) fyne.CanvasObject {
	return v.text(block, runs, segments(runs, block.Level, block.Checked))
}

func (v *blockView) text(block markdown.Block, runs []markdown.Run, styles []widget.RichTextSegment) fyne.CanvasObject {
	if len(runs) == 0 {
		styles = []widget.RichTextSegment{&widget.TextSegment{Text: " ", Style: widget.RichTextStyleInline}}
	}
	if v.editor == nil {
		view := widget.NewRichText(styles...)
		view.Wrapping = fyne.TextWrapWord
		return view
	}
	r := &richBlock{runs: runs, doc: v.editor, fallback: block.Start, end: block.End}
	r.Segments = styles
	r.Scroll = container.ScrollNone
	r.Wrapping = fyne.TextWrapWord
	r.ExtendBaseWidget(r)
	return r
}

func (v *blockView) table(b markdown.Block) fyne.CanvasObject {
	if len(b.Rows) == 0 || len(b.Rows[0]) == 0 {
		return v.rich(b, nil)
	}
	grid := container.NewVBox()
	var active *tableCell
	d := v.editor
	var model *markdown.Table
	if d != nil {
		if b.Start == d.from {
			active = d.cell
		}
		model = markdown.ReadTable(d.ui.selected.Text[b.Start:b.End])
	}
	for i, row := range b.Rows {
		line := container.NewGridWithColumns(len(b.Rows[0]))
		grid.Add(line)
		for j, runs := range row {
			if active != nil && i == active.row && j == active.col {
				bg := canvas.NewRectangle(colors.paper)
				bg.StrokeColor, bg.StrokeWidth = colors.accent, 2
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
			styles := segments(runs, b.Level, b.Checked)
			for _, seg := range styles {
				switch s := seg.(type) {
				case *widget.TextSegment:
					s.Style.Alignment = align
					s.Style.TextStyle.Bold = s.Style.TextStyle.Bold || i == 0
				case *widget.HyperlinkSegment:
					s.Alignment = align
				}
			}
			label := v.text(b, runs, styles)
			if cell, ok := label.(*richBlock); ok && model != nil && i < len(model.Cells) && j < len(model.Cells[i]) {
				cell.fallback = b.Start + model.CellOffset(i, j)
				cell.editCell = func(offset int) {
					d.enterCell(d.position(b.Start), i, j, max(0, offset-cell.fallback))
				}
			}
			bg := canvas.NewRectangle(colors.paper)
			if i == 0 {
				bg.FillColor = colors.subtle
			}
			line.Add(container.NewStack(bg, minimum(110, 32, inset(1, 1, 3, 3, label))))
		}
	}
	scroll := container.NewHScroll(container.NewStack(canvas.NewRectangle(colors.divider), inset(1, 1, 1, 1, grid)))
	if active != nil {
		active.scroll = scroll
	}
	return v.withPageWheel(scroll, scroll)
}

func (v *blockView) taskRow(block markdown.Block, label fyne.CanvasObject) fyne.CanvasObject {
	check := widget.NewCheck("", nil)
	check.SetChecked(block.Checked)
	if v.editor == nil {
		check.Disable()
	} else {
		check.OnChanged = func(checked bool) {
			v.editor.toggle(block.Offset, checked)
			// Refresh only this label. Keep the underlying runs unchanged so
			// unchecking still shows any explicit Markdown strikethrough.
			if text, ok := label.(*richBlock); ok {
				text.Segments = segments(text.runs, block.Level, checked)
				text.Refresh()
			}
		}
	}
	row := container.NewBorder(nil, nil, container.NewVBox(check), nil, label)
	return inset(0, 0, 18*float32(block.Depth), 0, row)
}

func (v *blockView) itemRow(block markdown.Block, label fyne.CanvasObject) fyne.CanvasObject {
	var marker fyne.CanvasObject = widget.NewLabel(block.Marker)
	if v.editor != nil && len(block.Runs) == 0 {
		// The marker is the only visible target on an empty row.
		area := &clickArea{content: marker, click: func(fyne.Position) { v.editor.edit(block.Start) }}
		area.ExtendBaseWidget(area)
		marker = area
	}
	row := container.NewBorder(nil, nil, container.NewVBox(marker), nil, label)
	return inset(1, 3, 18*float32(block.Depth), 0, row)
}

func (v *blockView) renderBlock(block markdown.Block) fyne.CanvasObject {
	var content fyne.CanvasObject
	top, bottom := float32(1), float32(3)
	switch block.Kind {
	case "image", "mermaid":
		return v.newPicture(block)
	case "heading":
		top = 9
		content = v.rich(block, block.Runs)
	case "table":
		content = v.table(block)
		bottom = 9
	case "rule":
		content = inset(5, 5, 0, 0, widget.NewSeparator())
	case "code":
		content = container.NewStack(canvas.NewRectangle(colors.subtle), container.NewPadded(v.rich(block, block.Runs)))
	case "task":
		content = v.taskRow(block, v.rich(block, block.Runs))
		top, bottom, block.Depth = 0, 0, 0
	case "item":
		return v.itemRow(block, v.rich(block, block.Runs))
	case "quote":
		line := canvas.NewRectangle(colors.divider)
		line.SetMinSize(fyne.NewSize(3, 0))
		content = container.NewBorder(nil, nil, line, nil, v.rich(block, block.Runs))
	default:
		content = v.rich(block, block.Runs)
	}
	content = inset(top, bottom, 18*float32(block.Depth), 0, content)
	if v.editor == nil {
		return content
	}
	area := &clickArea{content: content, click: func(fyne.Position) { v.editor.edit(block.Start) }}
	area.ExtendBaseWidget(area)
	return area
}
