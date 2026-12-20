package main

import (
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestStartupSize(t *testing.T) {
	for _, tt := range []struct {
		name                string
		area, current, want fyne.Size
	}{
		{"no display", fyne.Size{}, fyne.Size{}, fyne.NewSize(1180, 760)},
		{"laptop", fyne.NewSize(1440, 900), fyne.NewSize(510, 455), fyne.NewSize(1180, 760)},
		{"small", fyne.NewSize(1000, 700), fyne.NewSize(510, 310), fyne.NewSize(940, 630)},
		{"full HD", fyne.NewSize(1920, 1080), fyne.NewSize(510, 310), fyne.NewSize(1536, 907)},
		{"ultrawide", fyne.NewSize(3440, 1440), fyne.Size{}, fyne.NewSize(2048, 1210)},
		{"enlarged", fyne.NewSize(1920, 1080), fyne.NewSize(1640, 960), fyne.NewSize(1640, 960)},
		{"moved to smaller display", fyne.NewSize(1000, 700), fyne.NewSize(1640, 960), fyne.NewSize(940, 630)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := startupSize(tt.area, tt.current)
			if math.Abs(float64(got.Width-tt.want.Width)) > .5 || math.Abs(float64(got.Height-tt.want.Height)) > .5 {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStartupWithoutMonitor(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := test.NewWindow(widget.NewLabel("Unlocking"))
	defer w.Close()
	compact := fyne.NewSize(510, 310)
	sizeUnlockWindow(w, compact)
	if got := w.Canvas().Size(); got != compact {
		t.Fatalf("unlock window size %v, want %v", got, compact)
	}
	w.SetFullScreen(true)
	sizeStartupWindow(w)
	if got := w.Canvas().Size(); got != compact {
		t.Fatalf("resized fullscreen window to %v", got)
	}
	w.SetFullScreen(false)
	sizeStartupWindow(w)
	if got := w.Canvas().Size(); got != fyne.NewSize(1180, 760) {
		t.Fatalf("unexpected fallback size %v", got)
	}
}
