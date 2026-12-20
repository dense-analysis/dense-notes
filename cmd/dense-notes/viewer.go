package main

import (
	"image"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Fit the whole image first. At higher magnifications the viewport supports
// both pointer drags and native horizontal and vertical scrolling.
type zoomView struct {
	widget.BaseWidget
	scroll *container.Scroll
	image  *canvas.Image
	scale  float32
}

func zoomPreview(bitmap image.Image, controls fyne.CanvasObject) (*zoomView, fyne.CanvasObject) {
	view := &zoomView{image: canvas.NewImageFromImage(bitmap), scale: 1}
	view.ExtendBaseWidget(view)
	view.image.FillMode = canvas.ImageFillContain
	view.image.ScaleMode = canvas.ImageScaleFastest
	view.scroll = container.NewScroll(view)
	out := widget.NewButtonWithIcon("", theme.ZoomOutIcon(), nil)
	fit := widget.NewButton("Fit", nil)
	in := widget.NewButtonWithIcon("", theme.ZoomInIcon(), nil)
	set := func(scale float32) {
		view.zoom(scale)
		out.Enable()
		in.Enable()
		if view.scale <= 1 {
			out.Disable()
		}
		if view.scale >= 8 {
			in.Disable()
		}
	}
	out.OnTapped = func() { set(view.scale / 2) }
	in.OnTapped = func() { set(view.scale * 2) }
	fit.OnTapped = func() { set(1) }
	out.Disable()
	bar := container.NewBorder(nil, nil, container.NewHBox(out, fit, in), nil, controls)
	return view, container.NewBorder(nil, bar, nil, nil, view.scroll)
}

func (v *zoomView) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(v.image)
}

func (v *zoomView) MinSize() fyne.Size {
	size := v.scroll.Size()
	b := v.image.Image.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	scale := v.scale * min(size.Width/w, size.Height/h)
	return fyne.NewSize(w*scale, h*scale)
}

func (v *zoomView) zoom(scale float32) {
	// Preserve the point under the center while changing magnification.
	before, offset := v.Size(), v.scroll.Offset
	scale = max(1, min(8, scale))
	ratio := scale / v.scale
	v.scale = scale
	v.scroll.Refresh()
	after, viewport := v.Size(), v.scroll.Size()
	x := offset.X + (viewport.Width-before.Width)/2
	y := offset.Y + (viewport.Height-before.Height)/2
	v.scroll.ScrollToOffset(fyne.NewPos(x*ratio+(after.Width-viewport.Width)/2, y*ratio+(after.Height-viewport.Height)/2))
}

func (v *zoomView) Dragged(e *fyne.DragEvent) {
	v.scroll.ScrollToOffset(v.scroll.Offset.Subtract(fyne.NewPos(e.Dragged.DX, e.Dragged.DY)))
}

func (v *zoomView) DragEnd() {}
