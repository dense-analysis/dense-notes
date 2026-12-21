package main

import (
	"runtime"
	"testing"
)

func TestPickerKeepsCompletedTransfer(t *testing.T) {
	ui, _ := testWindow(t)
	ui.settings()
	overlays := ui.w.Canvas().Overlays()
	settings := overlays.Top()
	release := guardPicker(overlays)
	if overlays.Top() == settings {
		t.Fatal("picker did not cover the Settings controls")
	}
	summary := ui.zipPanel("Import complete", "Skipped 1 unchanged.")
	summary.Show()
	top := overlays.Top()
	release()
	if overlays.Top() != top {
		t.Fatal("picker discarded a transfer result")
	}
	summary.Hide()
	if overlays.Top() != settings {
		t.Fatal("picker left a stale overlay")
	}
}

func TestPickerFallbackCancel(t *testing.T) {
	ui, dir := testWindow(t)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	} else {
		t.Setenv("HOME", dir)
	}
	ui.settings()
	overlays := ui.w.Canvas().Overlays()
	settings := overlays.Top()
	for _, p := range []pathPicker{chooseZIP, chooseExport, chooseSSHKey, chooseImage} {
		// A software window has no native handle.
		ui.choosePath(p, func(string) { t.Error("used a cancelled selection") })
		if overlays.Top() == settings {
			t.Fatal("missing picker for", p.title)
		}
		tapViewerButton(t, ui, "Cancel")
		if overlays.Top() != settings {
			t.Fatal("cancel did not return to Settings")
		}
	}
}
