package main

import (
	"os"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func testWindow(t *testing.T) (*notesWindow, string) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	home := t.TempDir()
	b, err := notebook.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	w := a.NewWindow("Dense Notes")
	t.Cleanup(w.Close)
	return newWindow(w, b), home
}

func TestOfflineCredits(t *testing.T) {
	ui, _ := testWindow(t)
	ui.showLicense()
	if ui.w.Canvas().Overlays().Top() == nil {
		t.Fatal("missing credits and license")
	}
}

func TestOfflineEditor(t *testing.T) {
	ui, home := testWindow(t)
	a := fyne.CurrentApp()
	ui.create()
	ui.title.SetText("Meeting")
	ui.tags.SetText("work, sprint")
	a.Clipboard().SetContent("details")
	ui.body.paste(a.Clipboard(), "<b style='color:red'>details</b>")
	if ui.mode != "split" || ui.body.Text != "**details**" || a.Clipboard().Content() != "details" {
		t.Fatalf("paste: %q %q", ui.mode, ui.body.Text)
	}
	ui.body.Undo()
	if ui.body.Text != "" {
		t.Fatalf("undo paste: %q", ui.body.Text)
	}
	ui.body.SetText("- [ ] one\n\n| Day | Time |\n| --- | --- |\n| Thu | 4 |")
	ui.showMode("preview")
	for _, o := range test.LaidOutObjects(ui.preview.Content) {
		if check, ok := o.(*widget.Check); ok {
			test.Tap(check)
			break
		}
	}
	ui.pin.OnTapped()
	ui.changeView("Pinned")
	ui.search.SetText("absent")
	if ui.selected.ID != "" {
		t.Fatal("search retained a stale note")
	}
	ui.changeView("#work")
	if ui.selected.Title != "Meeting" || !ui.selected.Pinned {
		t.Fatal("missing tagged note")
	}
	opened, err := notebook.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	notes := opened.List("Pinned", "Meeting")
	if len(notes) != 1 || !strings.HasPrefix(notes[0].Text, "- [x] one") {
		t.Fatalf("rendered task was not saved on disk: %#v", notes)
	}
}

func TestFocusedShortcutsAndSaveRetry(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	original := ui.selected.ID
	ui.title.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyE, Modifier: fyne.KeyModifierShortcutDefault})
	if ui.mode != "preview" {
		t.Fatal("preview shortcut was lost while editing the title")
	}
	ui.showMode("edit")

	// Simulate a missing mount and then a retry when it is restored.
	dir := ui.book.Folder()
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	ui.body.SetText("keep this draft")
	if ui.saveErr == nil {
		t.Fatal("failed write reported as successful")
	}
	ui.poll()
	if ui.selected.Text != "keep this draft" {
		t.Fatal("automatic refresh discarded the draft")
	}
	if err := os.Rename(dir+".old", dir); err != nil {
		t.Fatal(err)
	}
	ui.body.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyN, Modifier: fyne.KeyModifierShortcutDefault})
	if ui.selected.ID == original || ui.saveErr != nil {
		t.Fatal("new note did not retry the save")
	}
	notes := ui.book.List("All notes", "keep this draft")
	if len(notes) != 1 || notes[0].ID != original {
		t.Fatal("lost a draft when switching notes")
	}
}
