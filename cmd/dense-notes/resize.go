package main

import (
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Keep the left edge of the editor stable while the window grows. Fyne
// clamps each split to its children's minimum widths when space is tight.
func paneSplit(left, right fyne.CanvasObject, width float32) *fyne.Container {
	split := container.NewHSplit(left, right)
	return container.New(&paneLayout{width: width, offset: split.Offset}, split)
}

type paneLayout struct {
	width  float32
	offset float64
}

func (p *paneLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize()
}

func (p *paneLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	split := objects[0].(*container.Split)
	if split.Offset != p.offset {
		// A divider drag changes Offset. Remember that width, but never
		// replace the preference just because the window got narrower.
		p.width = split.Leading.Size().Width
	}
	available := size.Width - theme.SizeForWidget(theme.SizeNameSplitThickness, split)
	p.offset = min(1, float64(p.width)/float64(max(1, available)))
	// Apply the ratio and size together. An animation callback can run a
	// frame late while the text cursor is blinking.
	split.Offset = p.offset
	split.Resize(size)
}

// Fyne reshapes an entire ellipsized label for every fractional width
// change, even when a short caption fits. Give the widget its full space
// but stop resizing the text once it fits. Keep native truncation, theme
// and accessibility for narrow panes, long titles and non-Latin scripts.
type lineLabel struct {
	widget.Label
}

func singleLine(text string) *lineLabel {
	l := &lineLabel{}
	l.Text = text
	l.Truncation = fyne.TextTruncateEllipsis
	l.SizeName = theme.SizeNameText
	l.ExtendBaseWidget(l)
	return l
}

func lineCaption(text string) *lineLabel {
	l := singleLine(text)
	l.SizeName = theme.SizeNameCaptionText
	l.Importance = widget.LowImportance
	return l
}

type lineRenderer struct {
	fyne.WidgetRenderer
	label *lineLabel
	width float32
}

func (l *lineLabel) CreateRenderer() fyne.WidgetRenderer {
	r := &lineRenderer{WidgetRenderer: l.Label.CreateRenderer(), label: l}
	r.measure()
	return r
}

func (r *lineRenderer) measure() {
	l := r.label
	th := l.Theme()
	text := fyne.MeasureText(l.Text, th.Size(l.SizeName), l.TextStyle)
	r.width = float32(math.Ceil(float64(text.Width + 2*th.Size(theme.SizeNameInnerPadding))))
}

func (r *lineRenderer) Layout(size fyne.Size) {
	width := min(size.Width, r.width)
	x := float32(0)
	switch r.label.Alignment {
	case fyne.TextAlignCenter:
		x = (size.Width - width) / 2
	case fyne.TextAlignTrailing:
		x = size.Width - width
	}
	r.WidgetRenderer.Layout(fyne.NewSize(width, size.Height))
	for _, obj := range r.Objects() {
		obj.Move(fyne.NewPos(x, 0))
	}
}

func (r *lineRenderer) Refresh() {
	r.WidgetRenderer.Refresh()
	r.measure()
	r.Layout(r.label.Size())
}
