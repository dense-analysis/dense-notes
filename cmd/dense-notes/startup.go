package main

import "fyne.io/fyne/v2"

func sizeUnlockWindow(w fyne.Window, compact fyne.Size) {
	// Wayland places the window on first show and won't let us reposition
	// it after unlock. Center the compact form in the notebook-sized frame.
	if area, _ := startupWorkArea(w, true); !area.IsZero() {
		compact = startupSize(area, w.Canvas().Size())
	}
	w.Resize(compact)
}

// Size the notebook once, after unlock. Leave subsequent resizes to the user.
func sizeStartupWindow(w fyne.Window) {
	if w.FullScreen() {
		return
	}
	area, maximized := startupWorkArea(w, false)
	if maximized {
		return
	}
	size := startupSize(area, w.Canvas().Size())
	if size != w.Canvas().Size() {
		w.Resize(size)
		if !area.IsZero() {
			w.CenterOnScreen() // no-op on Wayland
		}
	}
}

func startupSize(area, current fyne.Size) fyne.Size {
	base := fyne.NewSize(1180, 760)
	if area.Width <= 0 || area.Height <= 0 {
		return base
	}
	// Leave room for window borders, panels and the desktop. Keep an
	// already larger window and avoid stretching across an ultrawide.
	ideal := fyne.NewSize(min(area.Width*.8, 2048), area.Height*.84)
	limit := fyne.NewSize(area.Width*.94, area.Height*.9)
	return ideal.Max(base).Max(current).Min(limit)
}
