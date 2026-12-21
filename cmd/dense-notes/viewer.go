package main

import (
	"image"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Magnification is local to the viewer. The note only stores inline width.
type zoomView struct {
	widget.BaseWidget
	scroll                   *container.Scroll
	image                    *canvas.Image
	scale                    float32
	out, in                  *widget.Button
	close, remove, copyImage func()
}

func zoomPreview(bitmap image.Image) (*zoomView, fyne.CanvasObject) {
	view := &zoomView{image: canvas.NewImageFromImage(bitmap), scale: 1}
	view.ExtendBaseWidget(view)
	view.image.FillMode = canvas.ImageFillContain
	view.image.ScaleMode = canvas.ImageScaleFastest
	view.scroll = container.NewScroll(view)
	view.out = widget.NewButtonWithIcon("", theme.ZoomOutIcon(), func() { view.buttonZoom(view.scale / 2) })
	view.in = widget.NewButtonWithIcon("", theme.ZoomInIcon(), func() { view.buttonZoom(view.scale * 2) })
	fit := widget.NewButton("Fit", func() { view.buttonZoom(1) })
	view.out.Disable()
	hint := caption("Ctrl + scroll to zoom · Drag to pan")
	bar := buttonRow(actionControl(view.out), actionControl(fit), actionControl(view.in))
	controls := container.NewBorder(nil, nil, bar, nil, inset(0, 0, buttonGap, 0, hint))
	return view, container.NewBorder(nil, inset(buttonGap, 0, 0, 0, controls), nil, nil, view.scroll)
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

func controlHeld() bool {
	d, ok := fyne.CurrentApp().Driver().(desktop.Driver)
	return ok && d.CurrentKeyModifiers()&fyne.KeyModifierControl != 0
}

func wheelScale(dy float32) float32 {
	// Support fractional trackpad deltas and cap large accelerated steps.
	return float32(math.Exp2(float64(max(-1, min(1, dy/100)))))
}

func (v *zoomView) Scrolled(e *fyne.ScrollEvent) {
	if !controlHeld() {
		v.scroll.Scrolled(e)
		return
	}
	v.zoomAt(v.scale*wheelScale(e.Scrolled.DY), e.Position.Subtract(v.scroll.Offset))
}

func (v *zoomView) buttonZoom(scale float32) {
	v.zoom(scale)
	if c := fyne.CurrentApp().Driver().CanvasForObject(v); c != nil {
		c.Focus(v)
	}
}

func (v *zoomView) zoom(scale float32) {
	s := v.scroll.Size()
	v.zoomAt(scale, fyne.NewPos(s.Width/2, s.Height/2))
}

// Keep the image point under the pointer stationary, accounting for the
// centered image when only one dimension is larger than the viewport.
func (v *zoomView) zoomAt(scale float32, anchor fyne.Position) {
	scale = max(1, min(8, scale))
	if scale == v.scale {
		return
	}
	before := v.Size()
	point := v.scroll.Offset.Add(anchor)
	ratio := scale / v.scale
	v.scale = scale
	v.scroll.Refresh()
	after := v.Size()
	v.scroll.ScrollToOffset(fyne.NewPos(
		(point.X-before.Width/2)*ratio+after.Width/2-anchor.X,
		(point.Y-before.Height/2)*ratio+after.Height/2-anchor.Y,
	))
	v.out.Enable()
	v.in.Enable()
	if scale == 1 {
		v.out.Disable()
	}
	if scale == 8 {
		v.in.Disable()
	}
}

func (v *zoomView) Dragged(e *fyne.DragEvent) {
	v.scroll.ScrollToOffset(v.scroll.Offset.Subtract(fyne.NewPos(e.Dragged.DX, e.Dragged.DY)))
}

func (v *zoomView) DragEnd() {}

// Give Delete to the open picture only. Keyboard events return to the
// editor when the dialog closes, including after removing the link.
func (v *zoomView) activate(c fyne.Canvas, close, remove func()) {
	v.close, v.remove = close, remove
	c.Focus(v)
}

func (v *zoomView) FocusGained()   {}
func (v *zoomView) FocusLost()     {}
func (v *zoomView) TypedRune(rune) {}
func (v *zoomView) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeyDelete, fyne.KeyBackspace:
		if v.remove != nil {
			v.remove()
		}
	case fyne.KeyEscape:
		v.close()
	}
}

func (v *zoomView) TypedShortcut(shortcut fyne.Shortcut) {
	if _, ok := shortcut.(*fyne.ShortcutCopy); ok && v.copyImage != nil {
		v.copyImage()
	}
}
