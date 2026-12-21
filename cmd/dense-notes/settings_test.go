package main

import (
	"strconv"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestTrashSettings(t *testing.T) {
	for _, days := range []string{"-1", "0", "oops", "1", "9", "10", "60"} {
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

func TestOfflineSyncPanel(t *testing.T) {
	ui, _ := testWindow(t)
	for _, size := range []fyne.Size{fyne.NewSize(1180, 760), fyne.NewSize(808, 510)} {
		ui.w.Resize(size)
		c := ui.w.Canvas()
		ui.syncStatus()
		top := c.Overlays().Top()
		var open, save *widget.Button
		for _, obj := range test.LaidOutObjects(top) {
			if b, ok := obj.(*widget.Button); ok && b.Text == "Open Settings" {
				open = b
			}
		}
		if open == nil {
			t.Fatal("offline user cannot reach Settings")
		}
		test.Tap(open)
		if c.Overlays().Top() == top {
			t.Fatal("sync window was left open")
		}
		for _, obj := range test.LaidOutObjects(c.Overlays().Top()) {
			if b, ok := obj.(*widget.Button); ok && b.Text == "Save settings" {
				save = b
			}
		}
		if save == nil {
			t.Fatal("settings form missing")
		}
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(save)
		if c.Size().Height-pos.Y-save.Size().Height < 16 || c.Size().Width-pos.X-save.Size().Width < 20 {
			t.Fatal("save action too close to an edge", size, pos, save.Size())
		}
		c.OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
		if c.Overlays().Top() != nil || ui.details != nil {
			t.Fatal("stale modal overlay")
		}
	}
}

func TestGitSyncPanel(t *testing.T) {
	ui, _ := testWindow(t)
	s := ui.book.Settings()
	s.Repository = "git@host:owner/notes.git"
	s.KeyPath = "~/.ssh/id_ed25519"
	if err := ui.book.Configure(s); err != nil {
		t.Fatal(err)
	}
	ui.syncStatus()
	for _, state := range []struct {
		text       string
		importance widget.Importance
	}{
		{"Working…", widget.LowImportance},
		{"SSH host key mismatch", widget.DangerImportance},
		{"Updated 14:50", widget.LowImportance},
	} {
		ui.setSyncStatus(state.text)
		if ui.details == nil || !ui.details.Selectable || ui.details.Text != state.text {
			t.Fatal("Git status must be current and selectable")
		}
		if ui.git.Text != "Git   "+state.text || ui.git.Importance != state.importance {
			t.Fatal("incorrect sidebar sync status")
		}
	}
	tapViewerButton(t, ui, "Close")
	if ui.details != nil || ui.w.Canvas().Overlays().Top() != nil {
		t.Fatal("closing sync status left an active panel")
	}
}
