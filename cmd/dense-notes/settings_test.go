package main

import (
	"strconv"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestTrashSettings(t *testing.T) {
	for _, days := range []string{"9", "0", "oops", "10", "60"} {
		t.Run(days, func(t *testing.T) {
			ui, _ := testWindow(t)
			ui.settings()
			var duration *widget.Entry
			var save *widget.Button
			fields := 0
			for _, o := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
				switch v := o.(type) {
				case *widget.Entry:
					fields++
					if v.Text == strconv.Itoa(notebook.DefaultTrashDays) {
						duration = v
					}
				case *widget.Button:
					if v.Text == "Save settings" {
						save = v
					}
				}
			}
			if fields != 4 || duration == nil || save == nil {
				t.Fatalf("expected repository, branch, key and retention fields, got %d entries", fields)
			}
			duration.SetText(days)
			test.Tap(save)
			want, _ := strconv.Atoi(days)
			invalid := want < notebook.MinTrashDays
			if invalid {
				want = notebook.DefaultTrashDays
			}
			if actual := ui.book.Settings().TrashDays; actual != want {
				t.Errorf("retention %d, want %d", actual, want)
			}
			if (ui.w.Canvas().Overlays().Top() != nil) != invalid {
				t.Error("unexpected dialog state")
			}
		})
	}
}
