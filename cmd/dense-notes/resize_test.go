package main

import (
	"fmt"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// The usual test driver runs animations immediately. Hold its frame here
// to reproduce several native configure events within one event poll.
type frameDriver struct {
	fyne.Driver
	queued []*fyne.Animation
}

func (d *frameDriver) StartAnimation(a *fyne.Animation) {
	d.queued = append(d.queued, a)
}

type frameApp struct {
	fyne.App
	driver frameDriver
}

func (a *frameApp) Driver() fyne.Driver { return &a.driver }

func TestResizeCoalescesEachFrame(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	defer fyne.SetCurrentApp(a)
	held := &frameApp{App: a, driver: frameDriver{Driver: a.Driver()}}
	fyne.SetCurrentApp(held)
	panes := canvas.NewRectangle(ink)
	p := paneLayout{}
	resize := func(size fyne.Size) { p.Layout([]fyne.CanvasObject{panes}, size) }
	start := fyne.NewSize(1060, 720)
	final := fyne.NewSize(1224, 808)
	resize(start)
	for _, size := range []fyne.Size{final, start} {
		for i := range 40 {
			resize(fyne.NewSize(1100+float32(i), 760))
		}
		resize(size)
		if len(held.driver.queued) != 1 || panes.Size() == size {
			t.Fatal("intermediate sizes were laid out before the frame")
		}
		held.driver.queued[0].Tick(1)
		held.driver.queued = nil
		if panes.Size() != size {
			t.Fatalf("lost final size: %v, want %v", panes.Size(), size)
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
	book, err := notebook.Open(b.TempDir(), "dense-fixture-42", true)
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
