package main

import (
	"net/url"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func segments(runs []markdown.Run, level int) []widget.RichTextSegment {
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
		style.TextStyle.Strikethrough = run.Strike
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

func table(block markdown.Block) fyne.CanvasObject {
	t := &widget.TableSegment{}
	for _, align := range block.Align {
		switch align {
		case "right":
			t.Alignments = append(t.Alignments, fyne.TextAlignTrailing)
		case "center":
			t.Alignments = append(t.Alignments, fyne.TextAlignCenter)
		default:
			t.Alignments = append(t.Alignments, fyne.TextAlignLeading)
		}
	}
	for i, row := range block.Rows {
		cells := make([][]widget.RichTextSegment, len(row))
		for j, cell := range row {
			cells[j] = segments(cell, 0)
		}
		if i == 0 {
			t.Headers = cells
		} else {
			t.Rows = append(t.Rows, cells)
		}
	}
	return t.Visual()
}

func render(source string, toggle func(int)) fyne.CanvasObject {
	column := container.NewVBox()
	for _, block := range markdown.Parse(source) {
		rich := widget.NewRichText(segments(block.Runs, block.Level)...)
		rich.Wrapping = fyne.TextWrapWord
		var content fyne.CanvasObject = rich
		top, bottom := float32(1), float32(3)
		switch block.Kind {
		case "heading":
			top = 9
		case "table":
			content = table(block)
			bottom = 9
		case "rule":
			content = widget.NewSeparator()
		case "code":
			content = container.NewStack(canvas.NewRectangle(subtle), container.NewPadded(rich))
		case "quote":
			line := canvas.NewRectangle(divider)
			line.SetMinSize(fyne.NewSize(3, 0))
			content = container.NewBorder(nil, nil, line, nil, rich)
		case "task":
			check := widget.NewCheck("", nil)
			check.SetChecked(block.Checked)
			check.OnChanged = func(bool) { toggle(block.Offset) }
			content = container.NewBorder(nil, nil, container.NewVBox(check), nil, rich)
			top, bottom = 0, 0
		case "item":
			content = container.NewBorder(nil, nil, container.NewVBox(widget.NewLabel(block.Marker)), nil, rich)
			top, bottom = 0, 0
		}
		column.Add(inset(top, bottom, 18*float32(block.Depth), 0, content))
	}
	if len(column.Objects) == 0 {
		column.Add(caption("Choose Edit to write in Markdown."))
	}
	return inset(11, 28, 15, 20, column)
}
