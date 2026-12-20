package main

import (
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestResolveConflict(t *testing.T) {
	ui, _ := testWindow(t)
	save := func(n notebook.Note) notebook.Note {
		t.Helper()
		saved, err := ui.book.Save(n)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	n := notebook.New("work")
	n.Title, n.Text = "Plan", "**First version**"
	n = save(n)
	other := n
	n.Text += " approved"
	n = save(n)
	ui.search.SetText("approved")
	if ui.resolve.Visible() {
		t.Fatal("unexpected conflict action")
	}
	other.Text = "# Second version"
	other = save(other)
	ui.poll()
	if !ui.resolve.Visible() || !ui.selected.HasConflict || len(ui.notes) != 1 {
		t.Fatal("new conflict missing from editor with filtered list")
	}
	row := newRow().(*noteRow)
	row.update(n, true)
	row.update(ui.notes[0], true)
	if !strings.Contains(row.meta.Text, "Conflict") {
		t.Fatal("conflict marker missing on unchanged list row")
	}
	open := func() ([]*widget.Check, *widget.Button, *widget.Button) {
		t.Helper()
		test.Tap(ui.resolve)
		var checks []*widget.Check
		var apply, cancel *widget.Button
		var previews int
		for _, o := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
			switch v := o.(type) {
			case *widget.Check:
				checks = append(checks, v)
			case *widget.Button:
				switch v.Text {
				case "Keep selected":
					apply = v
				case "Cancel":
					cancel = v
				}
			case *widget.Label:
				if v.Selectable && (v.Text == n.Text || v.Text == other.Text) {
					previews++
				}
			}
		}
		if len(checks) != 2 || !checks[0].Checked || checks[1].Checked ||
			apply == nil || cancel == nil || previews != 2 {
			t.Fatalf("incomplete version picker: %d choices, %d bodies", len(checks), previews)
		}
		return checks, apply, cancel
	}
	_, _, cancel := open()
	test.Tap(cancel)
	if len(ui.book.Conflicts(n.ID)) != 2 {
		t.Fatal("cancel discarded a version")
	}
	checks, apply, _ := open()
	test.Tap(checks[0])
	if !apply.Disabled() {
		t.Fatal("cannot move every version to Trash")
	}
	test.Tap(checks[1])
	test.Tap(apply)
	if ui.resolve.Visible() || ui.selected.ID != other.ID || ui.selected.Text != other.Text || len(ui.book.Conflicts(other.ID)) != 0 {
		t.Fatal("editor did not follow kept version")
	}
	if trash := ui.book.List("Trash", ""); len(trash) != 1 || trash[0].ID != n.ID {
		t.Fatal("expected the other version in Trash")
	}
}
