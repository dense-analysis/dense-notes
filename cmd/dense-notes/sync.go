package main

import (
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// The fixed footprint keeps Settings and the status line still during sync.
type syncControl struct {
	view    *fyne.Container
	refresh *widget.Button
	ring    *canvas.Arc
	spin    *fyne.Animation
}

func newSyncControl(run func()) *syncControl {
	b := button("", "sync", run)
	ring := canvas.NewArc(0, 260, .76, colors.accent)
	ring.SetMinSize(fyne.NewSquareSize(17))
	ring.Hide()
	size := b.MinSize()
	spin := fyne.NewAnimation(time.Second, func(progress float32) {
		ring.StartAngle = 360 * progress
		ring.EndAngle = ring.StartAngle + 260
		ring.Refresh()
	})
	spin.Curve = fyne.AnimationLinear
	spin.RepeatCount = fyne.AnimationRepeatForever
	view := minimum(size.Width, size.Height, container.NewStack(b, container.NewCenter(ring)))
	return &syncControl{view: view, refresh: b, ring: ring, spin: spin}
}

func (c *syncControl) setBusy(busy bool) {
	if busy == c.ring.Visible() {
		return
	}
	if busy {
		c.refresh.Hide()
		c.ring.Show()
		if !colors.reduceMotion && fyne.CurrentApp().Settings().ShowAnimations() {
			c.spin.Start()
		}
	} else {
		c.spin.Stop()
		c.ring.Hide()
		c.refresh.Show()
	}
	c.view.Refresh()
}

func (ui *notesWindow) syncNow() {
	if !ui.retrySave() || ui.syncControl.ring.Visible() {
		return
	}
	if ui.book.Settings().Repository == "" {
		ui.settings()
		return
	}
	ui.book.Run()
	// The worker may not have dequeued our request yet. Give immediate
	// feedback until the next poll reports completion or an error.
	ui.setSyncStatus("Working…")
}

func (ui *notesWindow) setSyncStatus(status string) {
	busy := status == "Working…"
	ui.syncControl.setBusy(busy)
	if status == "" {
		status = "Off"
	}
	importance := widget.LowImportance
	if !busy && status != "Off" && !strings.HasPrefix(status, "Updated ") {
		importance = widget.DangerImportance
	}
	if ui.details != nil && ui.details.Text != status {
		ui.details.Importance = importance
		ui.details.SetText(status)
	}
	if text := "Git   " + status; ui.git.Text != text {
		ui.git.Importance = importance
		ui.git.SetText(text)
	}
}
