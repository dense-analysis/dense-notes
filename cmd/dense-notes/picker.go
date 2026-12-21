package main

import (
	"errors"
	"image/color"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/storage"
)

type pathPicker struct {
	title, accept, filter string
	extensions            []string
	folder, ssh           bool
}

var (
	chooseSSHKey = pathPicker{title: "Choose an SSH private key", accept: "Choose", ssh: true}
	chooseZIP    = pathPicker{
		title: "Choose a Dense Notes plaintext ZIP", accept: "Import",
		filter: "ZIP archives", extensions: []string{".zip"},
	}
	chooseExport = pathPicker{title: "Choose a folder for the plaintext ZIP", accept: "Export here", folder: true}
	chooseImage  = pathPicker{
		title: "Insert image", accept: "Insert", filter: "Images",
		extensions: []string{".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff"},
	}
	errNoPicker = errors.New("system file chooser unavailable")
	errNonlocal = errors.New("choose a local file or folder")
)

func (ui *notesWindow) choosePath(p pathPicker, selected func(string)) {
	complete := func(path string, err error) {
		if err == nil && path == "" {
			return // Cancelled. Never open another picker.
		}
		if err == nil && (!filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") || strings.ContainsRune(path, 0)) {
			err = errNonlocal
		}
		if err != nil {
			dialog.ShowError(err, ui.w)
			return
		}
		selected(path)
	}

	window, ok := ui.w.(driver.NativeWindow)
	if !ok {
		ui.fallbackPicker(p, complete)
		return
	}
	// Block a second operation even on Wayland where the portal may
	// have no parent window. Continue servicing redraws and workers.
	release := guardPicker(ui.w.Canvas().Overlays())
	window.RunNative(func(parent any) {
		p.open(parent, func(path string, err error) {
			fyne.Do(func() {
				release()
				if errors.Is(err, errNoPicker) {
					ui.fallbackPicker(p, complete)
					return
				}
				complete(path, err)
			})
		})
	})
}

func guardPicker(overlays fyne.OverlayStack) func() {
	guard := canvas.NewRectangle(color.Transparent)
	overlays.Add(guard)
	return func() {
		// Fyne also removes overlays above the one being removed.
		// Keep any ZIP completion message that arrived in the meantime.
		stack := overlays.List()
		i := slices.Index(stack, fyne.CanvasObject(guard))
		if i < 0 {
			return
		}
		above := slices.Clone(stack[i+1:])
		overlays.Remove(guard)
		for _, o := range above {
			overlays.Add(o)
		}
	}
}

func localPath(u fyne.URI) string {
	p := u.Path()
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// Retain access on desktops without a file chooser, e.g. minimal Linux
// installations with no session bus.
func (ui *notesWindow) fallbackPicker(p pathPicker, complete func(string, error)) {
	result := func(u fyne.URI, err error) {
		switch {
		case err != nil || u == nil:
			complete("", err)
		case u.Scheme() != "file" || u.Authority() != "":
			complete("", errNonlocal)
		default:
			complete(localPath(u), nil)
		}
	}
	var picker *dialog.FileDialog
	if p.folder {
		picker = dialog.NewFolderOpen(func(dir fyne.ListableURI, err error) { result(dir, err) }, ui.w)
	} else {
		picker = dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
			if file == nil {
				result(nil, err)
				return
			}
			uri := file.URI()
			file.Close()
			result(uri, err)
		}, ui.w)
		if len(p.extensions) > 0 {
			picker.SetFilter(storage.NewExtensionFileFilter(p.extensions))
		}
	}
	picker.SetTitleText(p.title)
	picker.SetConfirmText(p.accept)
	picker.Show()
}
