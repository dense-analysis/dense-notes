package main

import (
	"os"
	"path/filepath"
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

func TestDriveSettingsSelectsBrowserBeforeFolders(t *testing.T) {
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", "fixture.apps.googleusercontent.com")
	ui, _ := testWindow(t)
	ui.w.Resize(fyne.NewSize(808, 510))
	ui.settings()
	tapViewerButton(t, ui, "Connect Google Drive")
	c := ui.w.Canvas()
	var connect *widget.Button
	for _, o := range test.LaidOutObjects(c.Overlays().Top()) {
		if b, ok := o.(*widget.Button); ok {
			switch b.Text {
			case "Sign in with Google":
				connect = b
			case "Choose Drive folder":
				t.Error("direct connection requires no folder")
			}
		}
	}
	if connect == nil || connect.Disabled() || connect.Importance != widget.HighImportance {
		t.Fatal("missing Google browser sign-in")
	}
	tapViewerButton(t, ui, "Cancel")
	tapViewerButton(t, ui, "Cancel")
	if c.Overlays().Top() != nil || ui.book.Settings().Drive != "" {
		t.Fatal("cancel changed Drive or left a dialog open")
	}
}

func TestDisconnectRequiresSavingSettings(t *testing.T) {
	ui, home := testWindow(t)
	id := notebook.NewID()
	path := filepath.Join(home, "drive-"+id+".oauth")
	if err := os.WriteFile(path, []byte("test only"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := ui.book.Settings()
	settings.Drive = "google-oauth:" + id
	if err := ui.book.Configure(settings); err != nil {
		t.Fatal(err)
	}
	ui.settings()
	tapViewerButton(t, ui, "Turn off")
	tapViewerButton(t, ui, "Cancel")
	if _, err := os.Stat(path); err != nil || ui.book.Settings().Drive != settings.Drive {
		t.Fatal("cancel discarded an active connection")
	}
	ui.settings()
	tapViewerButton(t, ui, "Turn off")
	tapViewerButton(t, ui, "Save settings")
	if _, err := os.Stat(path); !os.IsNotExist(err) || ui.book.Settings().Drive != "" {
		t.Fatal("disconnect kept a local grant")
	}
}
