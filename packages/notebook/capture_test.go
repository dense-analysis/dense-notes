//go:build !android

package notebook

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScreenCapturePreference(t *testing.T) {
	b := testBook(t, Settings{})
	t.Setenv("DENSE_NOTES_HOME", b.dir)
	if ScreenCaptureBlocked(t.TempDir()) || DesktopScreenCaptureBlocked() {
		t.Fatal("capture should be available by default")
	}
	// Upgrade a notebook whose settings predate the capture checkbox.
	if err := os.WriteFile(filepath.Join(b.dir, "settings.json"), []byte(`{"TrashDays":7}`), 0600); err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	if s := b.Settings(); s.BlockScreenCapture || s.TrashDays != 7 {
		t.Fatalf("unexpected settings on upgrade: %+v", s)
	}
	for _, block := range []bool{true, false} {
		next := b.Settings()
		next.BlockScreenCapture = block
		if !sameGit(b.Settings(), next) {
			t.Fatal("changing capture protection should not trigger a sync")
		}
		if err := b.Configure(next); err != nil {
			t.Fatal(err)
		}
		invalid := next
		invalid.TrashDays = -1
		invalid.BlockScreenCapture = !block
		if b.Configure(invalid) == nil || DesktopScreenCaptureBlocked() != block {
			t.Fatal("rejected change affected the unlock window")
		}
		b = reopen(t, b)
		if b.Settings() != next {
			t.Fatalf("after restart got %+v, want %+v", b.Settings(), next)
		}
	}
}
