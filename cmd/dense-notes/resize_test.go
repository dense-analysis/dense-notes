package main

import (
	"fmt"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// Hold animations as the native driver can while another one is active.
type frameDriver struct {
	fyne.Driver
}

func (*frameDriver) StartAnimation(*fyne.Animation) {}

type frameApp struct {
	fyne.App
	driver frameDriver
}

func (a *frameApp) Driver() fyne.Driver { return &a.driver }

func TestResizePanesBeforePaint(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	defer fyne.SetCurrentApp(a)
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	fyne.SetCurrentApp(&frameApp{App: a, driver: frameDriver{Driver: a.Driver()}})
	pane := func(minWidth float32) fyne.CanvasObject {
		r := canvas.NewRectangle(colors.ink)
		r.SetMinSize(fyne.NewSize(minWidth, 100))
		return r
	}
	side, list, editor := pane(168), pane(240), pane(385)
	nav := paneSplit(side, list, 200)
	root := paneSplit(nav, editor, 532)
	check := func(size fyne.Size, sidebar, notes float32) {
		t.Helper()
		root.Resize(size)
		if side.Size() != fyne.NewSize(sidebar, size.Height) || list.Size() != fyne.NewSize(notes, size.Height) {
			t.Fatalf("at %v got sidebar %v, list %v, want widths %v, %v", size, side.Size(), list.Size(), sidebar, notes)
		}
		if x := editor.Position().X; x != sidebar+notes+8 || editor.Size() != fyne.NewSize(size.Width-x, size.Height) {
			t.Fatalf("at %v editor starts at %v with size %v", size, x, editor.Size())
		}
	}
	for i := range 80 {
		check(fyne.NewSize(1040+float32(i)*7.5, 700+float32(i)), 200, 328)
	}
	check(root.MinSize(), 168, 240)
	check(fyne.NewSize(1180, 760), 200, 328)

	// Fyne's drag handler uses SetOffset. Resizing the list must leave
	// the sidebar in place and both new widths must survive a squeeze.
	nav.Objects[0].(*container.Split).SetOffset(220.0 / 528)
	root.Objects[0].(*container.Split).SetOffset(600.0 / 1176)
	check(fyne.NewSize(1420, 800), 220, 376)
	check(root.MinSize(), 168, 240)
	check(fyne.NewSize(1180, 760), 220, 376)
}

func TestResizeKeepsEditorAndPicture(t *testing.T) {
	ui, picture := pictureFixture(t, strings.Repeat("Wrap these words ", 30)+"\n\n", "\n\nLast")
	ui.doc.edit(6)
	ui.body.selectBytes(5, 10)
	text, bitmap, row := ui.selected.Text, picture.picture.Image, ui.doc.activeRow
	for _, width := range []float32{1460, 1050, 808, 1180, 1640} {
		ui.w.Resize(fyne.NewSize(width, 640))
		if ui.doc.activeRow != row || ui.w.Canvas().Focused() != ui.body || ui.body.SelectedText() != "these" {
			t.Fatalf("resize to %v lost the active paragraph or selection", width)
		}
		if pictureInNote(t, ui) != picture || picture.picture.Image != bitmap || ui.selected.Text != text {
			t.Fatalf("resize to %v remounted the picture or changed the note", width)
		}
	}
}

func TestResizeLabelReusesWidthAndTruncates(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	l := lineCaption("3 of 8 checked")
	l.Alignment = fyne.TextAlignTrailing
	inner := test.WidgetRenderer(l).Objects()[0]
	check := func(width float32, want string) {
		t.Helper()
		l.Resize(fyne.NewSize(width, 40))
		if inner.Position().X+inner.Size().Width != width {
			t.Fatal("trailing label lost its alignment")
		}
		for _, obj := range test.WidgetRenderer(inner.(fyne.Widget)).Objects() {
			if text, ok := obj.(*canvas.Text); ok {
				if text.Text == want || want == "…" && strings.HasSuffix(text.Text, "…") {
					return
				}
				t.Fatalf("got %q, want %q", text.Text, want)
			}
		}
		t.Fatal("no text")
	}
	check(240, l.Text)
	short := inner.Size()
	check(380, l.Text)
	if inner.Size() != short {
		t.Fatal("text resized despite fitting")
	}
	l.SetText("Café • 川 • An unusually long title")
	check(80, "…")
	check(450, l.Text)
	l.SetText("OK")
	check(450, "OK")
	if inner.Size().Width >= short.Width {
		t.Fatal("stale width after text change")
	}
}

// Measure layout work independently of GL and the compositor. Fyne's
// software test driver flushes a frame for every individual window resize.
func BenchmarkWindowResize(b *testing.B) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(notesTheme{Theme: theme.LightTheme()})
	book, err := notebook.Open(b.TempDir(), fixturePassword(b), true)
	if err != nil {
		b.Fatal(err)
	}
	defer book.Close()
	for i := range 100 {
		n := notebook.New("personal", "work")
		n.Title = fmt.Sprintf("Meeting %d", i)
		n.Text = strings.Repeat("## Heading\n\nThis is a **long** paragraph with *emphasis* and [links](https://example.com/) to wrap on resize. Start writing!\n\n"+
			"- [ ] Plan\n- [ ] Write\n- [x] Review\n\n| Item | Time |\n| --- | --- |\n| Coffee | 9:00 |\n| Lunch | 12:00 |\n\n", 2)
		if _, err = book.Save(n); err != nil {
			b.Fatal(err)
		}
	}
	w := a.NewWindow("Dense Notes")
	defer w.Close()
	newWindow(w, book)
	w.Resize(fyne.NewSize(1050, 650))
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		w.Resize(fyne.NewSize(1050+float32((i+1)%360), 650+float32(i%120)))
	}
}
