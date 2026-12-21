//go:build linux && !android

package main

import (
	"os"
	"path/filepath"

	"dense.notes/packages/icons"
)

// Wayland resolves the app ID through the icon theme and desktop database.
// Give a portable copy a hidden identity without replacing an installed
// launcher, altering menus or pointing at a temporary AppImage mount.
func registerDesktopIcon() {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return
	}
	home := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(home) {
		user, err := os.UserHomeDir()
		if err != nil {
			return
		}
		home = filepath.Join(user, ".local", "share")
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	const desktop = "applications/app.densenotes.desktop"
	for _, dir := range append([]string{home}, filepath.SplitList(dirs)...) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, desktop)); !os.IsNotExist(err) {
			return
		}
	}
	icon := filepath.Join(home, "icons/hicolor/scalable/apps/app.densenotes.svg")
	if err := addIconFile(icon, icons.Resource("logo").Content()); err != nil && !os.IsExist(err) {
		return
	}
	_ = addIconFile(filepath.Join(home, desktop), []byte(`[Desktop Entry]
Type=Application
Name=Dense Notes
NoDisplay=true
Exec=dense-notes
Icon=app.densenotes
`))
}

func addIconFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}
