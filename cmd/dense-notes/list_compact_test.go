package main

import (
	"strings"
	"testing"
	"time"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestCompactNoteRow(t *testing.T) {
	a := test.NewApp()
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	defer a.Quit()
	n := notebook.New("Travel", "Ideas", "Weekend", "New York")
	n.Title = strings.Repeat("A long title ", 15)
	n.Text = "- [x] Read\n- [ ] Write\n- [ ] Pack\n\n```\n- [x] code\n```"
	n.Updated = time.Date(2024, 3, 6, 12, 34, 0, 0, time.Local).UnixMilli()
	r := newRow().(*noteRow)
	r.Resize(fyne.NewSize(340, 64))
	r.update(n, true)
	if r.tags.Position().X < r.meta.MinSize().Width {
		t.Fatal("tag chips overlap the date before the first resize")
	}
	if !r.ring.Visible() || r.progress.EndAngle != 120 || !strings.Contains(r.meta.Text, "Mar 6, 2024  12:34") {
		t.Fatal("expected 1/3 progress and a local date and time", r.progress.EndAngle, r.meta.Text)
	}
	if len(r.tags.Objects) != 5 {
		t.Fatal("missing chips and overflow indicator")
	}
	for _, width := range []float32{340, 240, 650} {
		r.Resize(fyne.NewSize(width, 64))
		if r.MinSize().Height > 65 || r.MinSize().Width > width {
			t.Fatalf("row will not fit: %v", r.MinSize())
		}
		for _, tag := range r.tags.Objects {
			if tag.Visible() && tag.Position().X+tag.Size().Width > r.tags.Size().Width+0.1 {
				t.Fatalf("tag extends beyond %g-wide column", width)
			}
		}
		if last := r.tags.Objects[4]; width == 650 && last.Visible() || width == 240 && !last.Visible() {
			t.Fatal("overflow label did not adjust after resizing")
		}
	}
	names := strings.Fields("one two three four five six seven eight nine ten")
	r.setTags(append([]string{strings.Repeat("Long", 100)}, names...))
	more := r.tags.Objects[len(r.tags.Objects)-1].(*canvas.Text)
	if !r.tags.Objects[0].Visible() || !more.Visible() || more.Text != "+10" {
		t.Fatal("a long first tag hid the overflow count")
	}
	for _, tc := range []struct {
		text  string
		angle float32
	}{{"- [ ] one", 0}, {"- [x] one", 360}, {"ordinary text", -1}} {
		n.Updated++
		n.Text, n.Tags = tc.text, nil
		r.update(n, false)
		if r.ring.Visible() != (tc.angle >= 0) || r.ring.Visible() && r.progress.EndAngle != tc.angle || len(r.tags.Objects) > 0 {
			t.Fatal("row retained stale progress or tags")
		}
	}
}

func TestTagTextCenteredOnPill(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	r := newRow().(*noteRow)
	w := test.NewWindow(r)
	defer w.Close()
	r.update(notebook.New("Guide"), false)
	w.Resize(fyne.NewSize(340, 64))
	chip := r.tags.Objects[0]
	var text *lineLabel
	var pill *canvas.Rectangle
	for _, obj := range test.LaidOutObjects(chip) {
		switch item := obj.(type) {
		case *lineLabel:
			if item.Text == "# Guide" {
				text = item
			}
		case *canvas.Rectangle:
			if item.CornerRadius > 0 {
				pill = item
			}
		}
	}
	if text == nil || pill == nil || text.Size().Height < text.MinSize().Height {
		t.Fatal("expected one complete tag label and a rounded background")
	}
	middle := func(obj fyne.CanvasObject) float32 {
		return a.Driver().AbsolutePositionForObject(obj).Y + obj.Size().Height/2
	}
	if delta := middle(text) - middle(pill); delta < -1 || delta > 1 {
		t.Fatalf("tag is %g units away from vertical center", delta)
	}
}
