//go:build cgo && !ci && !android && !ios && !wasm

package main

import (
	"image"
	"math"
	"os"
	"strconv"

	"fyne.io/fyne/v2"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// Fyne initializes GLFW in NewWindow. Before Show, the canvas doesn't
// reflect the user scale yet. Match Fyne's rounding to tenths.
func initialCanvasScale() float32 {
	s := fyne.CurrentApp().Settings().Scale()
	if value := os.Getenv("FYNE_SCALE"); value != "" {
		n, _ := strconv.ParseFloat(value, 32)
		s = float32(n)
	}
	if s <= 0 {
		return 1
	}
	return float32(math.Round(float64(s*10)) / 10)
}

// Fyne exposes canvas size but not monitor bounds. Use its GLFW backend
// on the UI thread. Software canvases fall back to the regular size.
func startupWorkArea(w fyne.Window, unlock bool) (area fyne.Size, maximized bool) {
	surface, ok := w.(interface{ RunWithContext(func()) })
	if !ok {
		return
	}
	wayland := glfw.GetPlatform() == glfw.PlatformWayland
	if unlock && !wayland {
		return
	}
	monitor := glfw.GetPrimaryMonitor()
	if monitor == nil {
		return
	}
	scale := w.Canvas().Scale()
	if unlock {
		s, _ := monitor.GetContentScale()
		scale = initialCanvasScale() * s
	} else {
		var win *glfw.Window
		surface.RunWithContext(func() { win = glfw.GetCurrentContext() })
		if win == nil {
			return
		}
		if win.GetAttrib(glfw.Maximized) == glfw.True {
			return area, true
		}
		if wayland {
			// Wayland reports physical output modes, uses logical window
			// sizes and hides global positions. Prefer the output matching
			// the window's (possibly fractional) scale.
			s, _ := win.GetContentScale()
			scale *= s
			for _, m := range glfw.GetMonitors() {
				if ms, _ := m.GetContentScale(); ms == float32(math.Ceil(float64(s))) {
					monitor = m
					break
				}
			}
		} else {
			x, y := win.GetPos()
			width, height := win.GetSize()
			center := image.Pt(x+width/2, y+height/2)
			for _, m := range glfw.GetMonitors() {
				x, y, width, height := m.GetWorkarea()
				if center.In(image.Rect(x, y, x+width, y+height)) {
					monitor = m
					break
				}
			}
		}
	}
	_, _, width, height := monitor.GetWorkarea()
	if scale <= 0 || width <= 0 || height <= 0 {
		return
	}
	return fyne.NewSize(float32(width)/scale, float32(height)/scale), false
}
