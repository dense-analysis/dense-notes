package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestPlaintextExportPrompt(t *testing.T) {
	ui, _ := testWindow(t)
	ui.w.Resize(fyne.NewSize(900, 575))
	ui.settings()
	settings := ui.w.Canvas().Overlays().Top()
	var export *widget.Button
	for _, o := range test.LaidOutObjects(settings) {
		if b, ok := o.(*widget.Button); ok && b.Text == "Export plaintext ZIP" {
			export = b
		}
	}
	if export == nil {
		t.Fatal("missing plaintext export control")
	}
	test.Tap(export)
	var cancel *widget.Button
	var warning, choose bool
	for _, o := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		switch v := o.(type) {
		case *widget.Label:
			if strings.Contains(v.Text, "Anyone") && strings.Contains(v.Text, "archived") &&
				strings.Contains(v.Text, "images") && strings.Contains(v.Text, "Trash") {
				warning = true
			}
		case *widget.Button:
			if v.Text == "Cancel" {
				cancel = v
			}
			if v.Text == "Choose folder" {
				choose = true
			}
		}
	}
	if cancel == nil || !warning || !choose {
		t.Fatal("expected disclosure before choosing an export folder")
	}
	test.Tap(cancel)
	if export.Disabled() || ui.w.Canvas().Overlays().Top() != settings {
		t.Fatal("cancel did not return to settings")
	}
}

func TestDesktopExportZIP(t *testing.T) {
	ui, _ := testWindow(t)
	dir := t.TempDir()
	if _, err := exportZIP(ui.book, dir, nil); err == nil {
		t.Fatal("expected an error for an empty notebook")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("failed export left a partial archive", err)
	}
	n := notebook.New("work")
	n.Title, n.Text, n.Archived = "Trip", "# Hiking", true
	if _, err := ui.book.Save(n); err != nil {
		t.Fatal(err)
	}
	var written int
	path, err := exportZIP(ui.book, dir, func(done, total int) {
		written = done
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || filepath.Ext(files[0].Name()) != ".zip" {
			t.Fatal("expected only the final ZIP in the destination", err)
		}
	})
	if err != nil || written != 1 {
		t.Fatal("archive did not finish", err)
	}
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("expected a private file", err)
	}
	next, err := exportZIP(ui.book, dir, nil)
	if err != nil || path == next {
		t.Fatal("second export reused the first archive", err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "notes/"+n.ID+".md" {
		t.Fatal("unexpected ZIP contents")
	}
	r, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil || !strings.HasSuffix(string(data), n.Text) {
		t.Fatal("missing plaintext Markdown", err)
	}

	sub := filepath.Join(ui.book.Folder(), "nested")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{ui.book.Folder(), sub} {
		if _, err := exportZIP(ui.book, folder, nil); err == nil {
			t.Fatal("wrote a plaintext ZIP among encrypted notes")
		}
	}
	link := filepath.Join(dir, "link")
	if os.Symlink(sub, link) == nil {
		if _, err := exportZIP(ui.book, link, nil); err == nil {
			t.Fatal("followed a link into the encrypted notebook")
		}
	}
}
