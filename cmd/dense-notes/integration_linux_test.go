//go:build linux && !android

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableWaylandIcon(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "test")
	registerDesktopIcon()
	entry := filepath.Join(dir, "applications", "app.densenotes.desktop")
	raw, err := os.ReadFile(entry)
	if err != nil || !strings.Contains(string(raw), "NoDisplay=true") || !strings.Contains(string(raw), "Icon=app.densenotes") {
		t.Fatal("missing identity", err)
	}
	icon := filepath.Join(dir, "icons/hicolor/scalable/apps/app.densenotes.svg")
	if info, err := os.Stat(icon); err != nil || info.Size() == 0 {
		t.Fatal("missing icon", err)
	}
	if err := os.WriteFile(entry, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	registerDesktopIcon()
	if data, _ := os.ReadFile(entry); string(data) != "existing" {
		t.Fatal("replaced installed launcher")
	}
}
