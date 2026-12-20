package main

import (
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// A single Wayland event poll can deliver many intermediate sizes. Apply
// the latest to both pane dividers together on the UI thread before paint.
// Divider drags themselves still update immediately inside the split.
type paneLayout struct {
	latest  fyne.Size
	pending bool
}

func (p *paneLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize()
}

func (p *paneLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	p.latest = size
	panes := objects[0]
	if p.pending || size == panes.Size() {
		return
	}
	if panes.Size().IsZero() {
		panes.Resize(size)
		return
	}
	// A zero-duration animation is a one-shot frame callback. No timer
	// or background goroutine is needed to finish a drag.
	p.pending = true
	fyne.NewAnimation(0, func(float32) {
		p.pending = false
		panes.Resize(p.latest)
	}).Start()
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
