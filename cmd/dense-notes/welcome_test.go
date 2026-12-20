package main

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"strings"
	"testing"

	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/test"
)

// Exercise the real sample as one document. Earlier edits change offsets
// for the table, the following diagram and both image links.
func TestWelcomeEditingAndDrop(t *testing.T) {
	ui, _ := testWindow(t)
	dir := t.TempDir()
	book, err := notebook.OpenApp(dir, fixturePassword(t), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	ui.book = book
	d, e := ui.doc, ui.body
	d.background = func(f func()) { f() }
	ui.refresh(true)
	ui.focusBody()
	if ui.selected.ID == "" {
		t.Fatal("welcome not selected")
	}
	place := func(word string) {
		t.Helper()
		off := strings.Index(ui.selected.Text, word)
		if off < 0 {
			t.Fatalf("missing %q", word)
		}
		d.place(off, false)
	}
	enter := func() { e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn}) }
	place("Pack for two")
	test.Type(e, "### ")
	place("\n- [ ] Fill")
	enter()
	test.Type(e, "Bring *maps* and _rope_")
	place("\n## Plan the route")
	test.Type(e, "~~~typescript")
	enter()
	test.Type(e, "const text = '*literal*'")
	table := strings.Index(ui.selected.Text, "| Stop |")
	if table < 0 {
		t.Fatal("missing route table")
	}
	d.enterCell(table, 1, 0, 0)
	if d.cell == nil {
		t.Fatal("new code block swallowed the route table")
	}
	d.editTable("addRow")
	test.Type(e, "*North pier*")
	uri, original := testPicture(t)
	ui.w = nativeDropWindow{ui.w, driver.WaylandWindowContext{}}
	d.dropImages(fyne.NewPos(0, 0), []fyne.URI{uri})
	text := ui.selected.Text
	for _, snippet := range []string{
		"### Pack for two",
		"- [ ] Bring **maps** and _rope_\n- [ ] Fill",
		"~~~typescript\nconst text = '*literal*'\n~~~\n## Plan",
		"**North pier**", "```mermaid\nflowchart LR", "[^shore]:",
	} {
		if !strings.Contains(text, snippet) {
			t.Fatalf("lost %q in %s", snippet, text)
		}
	}
	paths := markdown.Images(text)
	if len(paths) != 2 || strings.Index(text, paths[1]) < strings.Index(text, "Lookout |") ||
		strings.Index(text, paths[1]) > strings.Index(text, "Select a cell") {
		t.Fatalf("dropped image not after the table: %s", text)
	}
	book.Close()
	reopened, err := notebook.OpenApp(dir, fixturePassword(t), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	notes := reopened.List("All notes", "")
	if len(notes) != 1 || notes[0].Text != text {
		t.Fatal("changed after restart")
	}
	var buf bytes.Buffer
	if err := reopened.ExportPlaintext(&buf, nil); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(z, "notes/"+paths[1])
	if err != nil || len(z.File) != 3 || !bytes.Equal(got, original) {
		t.Fatal("missing image in export", err)
	}
}
