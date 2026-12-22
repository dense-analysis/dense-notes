package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	densenotes "dense.notes"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func captureCheckbox(ui *notesWindow) *widget.Check {
	for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		if c, ok := obj.(*widget.Check); ok && c.Text == "Block screenshots and screen recordings" {
			return c
		}
	}
	return nil
}

func TestScreenCaptureSettings(t *testing.T) {
	ui, home := testWindow(t)
	var calls []bool
	ui.capture.set = func(block bool) error {
		calls = append(calls, block)
		return nil
	}
	toggle := func(want bool, action string) {
		t.Helper()
		ui.settings()
		c := captureCheckbox(ui)
		if c == nil || c.Checked != want {
			t.Fatalf("expected screen capture checkbox with checked = %v", want)
		}
		if c.Size().Width < c.MinSize().Width {
			t.Fatalf("capture checkbox clipped to %v, need %v", c.Size(), c.MinSize())
		}
		test.Tap(c)
		tapViewerButton(t, ui, action)
	}
	toggle(false, "Cancel")
	if len(calls) != 0 || ui.book.Settings().BlockScreenCapture {
		t.Fatal("cancel changed screen capture")
	}
	ui.w.Resize(fyne.NewSize(808, 510))
	toggle(false, "Save settings")
	if !slices.Equal(calls, []bool{true}) || !notebook.ScreenCaptureBlocked(home) {
		t.Fatal("did not apply and save capture protection")
	}
	toggle(true, "Save settings")
	if !slices.Equal(calls, []bool{true, false}) || notebook.ScreenCaptureBlocked(home) {
		t.Fatal("did not remove capture protection")
	}
}

func TestScreenCaptureUnsupported(t *testing.T) {
	ui, home := testWindow(t)
	s := ui.book.Settings()
	s.BlockScreenCapture = true
	if err := ui.book.Configure(s); err != nil {
		t.Fatal(err)
	}
	ui.settings()
	if captureCheckbox(ui) != nil {
		t.Fatal("offered unsupported screen capture control")
	}
	tapViewerButton(t, ui, "Save settings")
	if !notebook.ScreenCaptureBlocked(home) {
		t.Fatal("lost saved preference on an unsupported platform")
	}
}

func TestScreenCaptureFailureBeforeShowingNotes(t *testing.T) {
	ui, home := testWindow(t)
	settings := ui.book.Settings()
	settings.BlockScreenCapture = true
	if err := ui.book.Configure(settings); err != nil {
		t.Fatal(err)
	}
	w := fyne.CurrentApp().NewWindow("Unlock")
	progress := widget.NewLabel("Opening notes…")
	w.SetContent(progress)
	u := &unlockWindow{w: w, capture: captureControl{set: func(bool) error {
		return errors.New("unavailable")
	}}}
	u.showNotebook(ui.book, "")
	if w.Content() != progress || w.Canvas().Overlays().Top() == nil {
		t.Fatal("expected a warning before replacing the unlock screen")
	}
	tapViewerButton(t, &notesWindow{w: w}, "Close")
	if !notebook.ScreenCaptureBlocked(home) {
		t.Fatal("opening failure cleared the saved preference")
	}
}

func TestScreenCaptureSaveFailures(t *testing.T) {
	ui, home := testWindow(t)
	next := ui.book.Settings()
	next.BlockScreenCapture = true
	denied := errors.New("capture setting unavailable")
	ui.capture.set = func(bool) error { return denied }
	if err := ui.saveSettings(next); !errors.Is(err, denied) || ui.book.Settings().BlockScreenCapture {
		t.Fatalf("expected platform error without saving, got %v", err)
	}
	if err := os.Mkdir(filepath.Join(home, "settings.json"), 0700); err != nil {
		t.Fatal(err)
	}
	var calls []bool
	ui.capture.set = func(block bool) error {
		calls = append(calls, block)
		return nil
	}
	if err := ui.saveSettings(next); err == nil || !slices.Equal(calls, []bool{true, false}) || ui.capture.blocked {
		t.Fatalf("expected to restore previous capture setting on failure, got calls %v, error %v", calls, err)
	}
}

func TestScreenCaptureStaysBlockedOnFailure(t *testing.T) {
	ui, home := testWindow(t)
	ui.capture.set = func(bool) error { return nil }
	next := ui.book.Settings()
	next.BlockScreenCapture = true
	if err := ui.saveSettings(next); err != nil {
		t.Fatal(err)
	}
	next.BlockScreenCapture = false
	denied := errors.New("cannot lift protection")
	ui.capture.set = func(bool) error { return denied }
	if err := ui.saveSettings(next); !errors.Is(err, denied) || !notebook.ScreenCaptureBlocked(home) {
		t.Fatalf("expected native failure and restored preference, got %v", err)
	}
	ui.capture.set = func(bool) error {
		t.Fatal("lifted protection before validating settings")
		return nil
	}
	next.Repository = "https://example.org/invalid"
	if err := ui.saveSettings(next); err == nil || !notebook.ScreenCaptureBlocked(home) {
		t.Fatal("expected invalid repository to leave capture blocked")
	}
}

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

func TestOfflineSyncOpensSettings(t *testing.T) {
	ui, _ := testWindow(t)
	for _, size := range []fyne.Size{fyne.NewSize(1180, 760), fyne.NewSize(808, 510)} {
		ui.w.Resize(size)
		c := ui.w.Canvas()
		ui.syncNow()
		var save *widget.Button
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

func TestSyncFeedbackStaysInSidebar(t *testing.T) {
	ui, _ := testWindow(t)
	s := ui.book.Settings()
	s.Repository = "git@host:owner/notes.git"
	s.KeyPath = "~/.ssh/id_ed25519"
	if err := ui.book.Configure(s); err != nil {
		t.Fatal(err)
	}
	ui.syncNow()
	if ui.w.Canvas().Overlays().Top() != nil || !ui.syncControl.ring.Visible() || ui.syncControl.refresh.Visible() {
		t.Fatal("manual sync should show progress in place")
	}
	ui.settings()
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
		if ui.syncControl.ring.Visible() != (state.text == "Working…") || ui.syncControl.refresh.Visible() == ui.syncControl.ring.Visible() {
			t.Fatal("stale progress indicator")
		}
		if ui.git.Text != "Git   "+state.text || ui.git.Importance != state.importance {
			t.Fatal("incorrect sidebar sync status")
		}
	}
	tapViewerButton(t, ui, "Cancel")
	if ui.details != nil || ui.w.Canvas().Overlays().Top() != nil {
		t.Fatal("closing sync status left an active panel")
	}
}

func TestCreditsNavigation(t *testing.T) {
	ui, _ := testWindow(t)
	ui.w.Resize(fyne.NewSize(808, 510))
	ui.settings()
	settings := ui.w.Canvas().Overlays().Top()
	tapViewerButton(t, ui, "Credits and license")
	check := func(want string) {
		t.Helper()
		for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
			if text, ok := obj.(*widget.Label); ok && text.Text == want {
				return
			}
		}
		t.Fatal("missing credits or incomplete license")
	}
	check("Version " + densenotes.Version())
	tapViewerButton(t, ui, "View full license")
	check(densenotes.License)
	tapViewerButton(t, ui, "Back to credits")
	check("Version " + densenotes.Version())
	tapViewerButton(t, ui, "Close")
	if ui.w.Canvas().Overlays().Top() != settings {
		t.Fatal("closing credits lost settings")
	}
}
