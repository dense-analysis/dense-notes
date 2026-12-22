package main

import (
	"errors"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
)

func selectionWindow(t *testing.T, text string) *notesWindow {
	t.Helper()
	ui, _ := testWindow(t)
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.doc.store(text)
	ui.doc.reset()
	ui.focusBody()
	return ui
}

func dragSelection(t *testing.T, ui *notesWindow, from, to fyne.Position) {
	t.Helper()
	test.Drag(ui.w.Canvas(), from, to.X-from.X, to.Y-from.Y)
	if ui.w.Canvas().Focused() != ui.body {
		t.Fatal("selection lost editor focus")
	}
}

func selectionPoint(t *testing.T, d *document, block, offset int) fyne.Position {
	t.Helper()
	b, _ := blockLabel(d.rendered[block].view)
	if b == nil {
		t.Fatalf("no label at %d", block)
	}
	var point fyne.Position
	b.glyphs(func(g glyphRun) bool {
		if g.start <= offset && offset <= g.end {
			point = fyne.CurrentApp().Driver().AbsolutePositionForObject(b).AddXY(g.x(offset), g.pos.Y+g.text.Size().Height/2)
			return false
		}
		return true
	})
	if point.IsZero() {
		t.Fatalf("missing offset %d at block %d", offset, block)
	}
	return point
}

func TestSelectRenderedParagraph(t *testing.T) {
	const text = "Keep **bold 🍵** text\n\nNext"
	ui := selectionWindow(t, text)
	e, d := ui.body, ui.doc
	start := selectionPoint(t, d, 0, len("Keep **"))
	end := selectionPoint(t, d, 0, len("Keep **bold 🍵"))
	dragSelection(t, ui, start, end)
	if got := e.SelectedText(); got != "bold 🍵" || len(e.live.highlight.Objects) == 0 {
		t.Fatalf("selected %q with %d highlights", got, len(e.live.highlight.Objects))
	}
	var plain, html string
	d.writeHTML = func(p, h string) error { plain, html = p, h; return nil }
	clip := fyne.CurrentApp().Clipboard()
	e.TypedShortcut(&fyne.ShortcutCopy{Clipboard: clip})
	if plain != "bold 🍵" || !strings.Contains(html, "<strong>bold 🍵</strong>") || ui.selected.Text != text {
		t.Fatalf("copy offered %q %q and left %q", plain, html, ui.selected.Text)
	}
	e.TypedShortcut(&fyne.ShortcutCut{Clipboard: clip})
	if ui.selected.Text != "Keep  text\n\nNext" {
		t.Fatalf("cut left %q", ui.selected.Text)
	}
	e.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != text {
		t.Fatal("undo cut", ui.selected.Text)
	}
}

func TestSelectActiveAndSource(t *testing.T) {
	ui := selectionWindow(t, "one two three")
	e, d := ui.body, ui.doc
	d.place(0, false)
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	for _, source := range []bool{false, true} {
		if d.source != source {
			ui.toggleSource()
		}
		if source {
			e.SetText("one **two** three")
		}
		p := position(e)
		e.setCursor(len(e.Text) - len(" three"))
		from := p.Add(e.CursorPosition()).AddXY(1, 8)
		e.setCursor(len("one "))
		to := p.Add(e.CursorPosition()).AddXY(1, 8)
		dragSelection(t, ui, from, to)
		want := "two"
		if source {
			want = "**two**"
		}
		if got := e.SelectedText(); got != want {
			t.Fatalf("source=%t selected %q", source, got)
		}
		d.writeHTML = func(p, h string) error {
			if source {
				t.Fatal("Markdown copy wrote HTML")
			}
			return errors.New("text only")
		}
		clip := fyne.CurrentApp().Clipboard()
		e.TypedShortcut(&fyne.ShortcutCopy{Clipboard: clip})
		if clip.Content() != want {
			t.Fatalf("copied %q", clip.Content())
		}
		e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
		if ui.selected.Text != "one  three" {
			t.Fatal("Backspace", ui.selected.Text)
		}
	}
}

func TestSelectAcrossParagraphs(t *testing.T) {
	const text = "Keep **tea**\n\nCoffee\n\n_soup_ here"
	ui := selectionWindow(t, text)
	d, e := ui.doc, ui.body
	for _, backward := range []bool{false, true} {
		d.reset()
		a := selectionPoint(t, d, 0, len("Keep **"))
		b := selectionPoint(t, d, strings.Index(text, "_soup"), strings.Index(text, "_ here"))
		if backward {
			a, b = b, a
		}
		dragSelection(t, ui, a, b)
		plain, source := d.rangeMarkdown()
		if plain != "tea\n\nCoffee\n\nsoup" || source != "**tea**\n\nCoffee\n\n_soup_" || len(d.highlights.Objects) < 2 {
			t.Fatalf("backward=%t plain=%q source=%q rows=%d", backward, plain, source, len(d.highlights.Objects))
		}
		e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
		if ui.selected.Text != "Keep  here" || d.span != nil || len(d.highlights.Objects) != 0 {
			t.Fatalf("delete left %q", ui.selected.Text)
		}
		e.TypedShortcut(&fyne.ShortcutUndo{})
		if ui.selected.Text != text {
			t.Fatal("undo", ui.selected.Text)
		}
	}
}

func TestSelectAcrossList(t *testing.T) {
	const text = "Lead words\n\n- [ ] Parent\n- [x] Tea\n- [ ] Coffee\n\nEnd"
	ui := selectionWindow(t, text)
	d := ui.doc
	checkRange := func(anchor, caret int) {
		t.Helper()
		if d.span == nil || *d.span != (textRange{anchor, caret}) || len(d.highlights.Objects) == 0 {
			t.Fatalf("want %d to %d, got %+v in %q", anchor, caret, d.span, ui.selected.Text)
		}
	}
	tea, coffee := strings.Index(text, "Tea")+1, strings.Index(text, "Coffee")+3
	a := selectionPoint(t, d, strings.Index(text, "- [x]"), tea)
	b := selectionPoint(t, d, strings.Index(text, "- [ ] Coffee"), coffee)
	dragSelection(t, ui, b, a)
	checkRange(coffee, tea)
	tapTool(t, ui, "Increase indent")
	if d.marker == nil || d.marker.Depth != 1 {
		t.Fatalf("selected items remained at the top level in %q", ui.selected.Text)
	}
	checkRange(strings.Index(ui.selected.Text, "Coffee")+3, strings.Index(ui.selected.Text, "Tea")+1)
	tapTool(t, ui, "Decrease indent")
	checkRange(coffee, tea)
	if ui.selected.Text != text {
		t.Fatal("lost list structure", ui.selected.Text)
	}
	for _, fromList := range []bool{true, false} {
		d.reset()
		a := selectionPoint(t, d, 0, len("Lead "))
		b := selectionPoint(t, d, strings.Index(text, "- [ ] Coffee"), coffee)
		if fromList {
			dragSelection(t, ui, b, a)
			checkRange(coffee, len("Lead "))
		} else {
			dragSelection(t, ui, a, b)
			checkRange(len("Lead "), coffee)
		}
		ui.body.TypedShortcut(&fyne.ShortcutSelectAll{})
		checkRange(0, len(text))
		ui.body.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
		if ui.selected.Text != "" || d.listBar.Visible() {
			t.Fatalf("Select all and Backspace left %q", ui.selected.Text)
		}
		ui.body.TypedShortcut(&fyne.ShortcutUndo{})
		if ui.selected.Text != text {
			t.Fatal("undo did not restore list", ui.selected.Text)
		}
	}
}

func TestShiftSelectAcrossParagraphs(t *testing.T) {
	const text = "First\n\nSecond"
	ui := selectionWindow(t, text)
	d, e := ui.doc, ui.body
	d.place(len("Fir"), false)
	shift := &fyne.KeyEvent{Name: desktop.KeyShiftLeft}
	e.KeyDown(shift)
	for range 6 {
		e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	}
	e.KeyUp(shift)
	if got, _ := d.rangeMarkdown(); got != "st\n\nSe" {
		t.Fatalf("extended selection %q", got)
	}
	e.KeyDown(shift)
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyLeft})
	e.KeyUp(shift)
	if got, _ := d.rangeMarkdown(); got != "st\n\nS" {
		t.Fatalf("retracted selection %q", got)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnter})
	if ui.selected.Text != "Fir\necond" {
		t.Fatalf("Enter inserted %q", ui.selected.Text)
	}
	e.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != text {
		t.Fatal("undo", ui.selected.Text)
	}
	e.TypedShortcut(&fyne.ShortcutSelectAll{})
	test.Type(e, "New")
	if ui.selected.Text != "New" {
		t.Fatal("replace all", ui.selected.Text)
	}
}

func TestCopySelectedDiagramAndSource(t *testing.T) {
	const raw = "~~~mermaid\nflowchart LR\nA[Start] --> B[Finish]\n~~~"
	ui := selectionWindow(t, raw)
	d, e := ui.doc, ui.body
	clip := fyne.CurrentApp().Clipboard()
	images, html := 0, 0
	d.writeImage = func(p, h string, png []byte) error {
		if !strings.Contains(h, "data:image/png;base64,") || !strings.HasPrefix(string(png), "\x89PNG") {
			t.Fatal("diagram copy did not offer both PNG and HTML")
		}
		images++
		return nil
	}
	d.writeHTML = func(p, h string) error {
		if !strings.Contains(h, "data:image/png;base64,") || !strings.Contains(h, "<strong>Tea</strong>") {
			t.Fatal("mixed selection missing diagram or formatted text")
		}
		html++
		return nil
	}
	copyAll := func() {
		e.TypedShortcut(&fyne.ShortcutSelectAll{})
		e.TypedShortcut(&fyne.ShortcutCopy{Clipboard: clip})
	}
	copyAll()
	if images != 1 || html != 0 || d.rendered[0].block.Kind != "mermaid" {
		t.Fatal("copy should keep the diagram mounted")
	}
	ui.toggleSource()
	copyAll()
	if clip.Content() != raw || images != 1 || html != 0 {
		t.Fatal("source should copy the diagram syntax as text")
	}
	ui.toggleSource()
	d.store("**Tea**\n\n" + raw)
	d.reset()
	copyAll()
	if images != 1 || html != 1 {
		t.Fatal("mixed selection should copy one HTML fragment")
	}
}

func TestShiftSelectionAcrossStyledHeading(t *testing.T) {
	const text = "## Get **milk**\n\n- [x] Berries"
	ui := selectionWindow(t, text)
	d, e := ui.doc, ui.body
	d.place(len("## Get "), false)
	shift := &fyne.KeyEvent{Name: desktop.KeyShiftLeft}
	e.KeyDown(shift)
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnd})
	e.KeyUp(shift)
	if plain, source := d.rangeMarkdown(); plain != "milk" || source != "**milk**" {
		t.Fatalf("selected %q, %q", plain, source)
	}
	e.TypedRune('🍵')
	if !strings.Contains(ui.selected.Text, "🍵") || strings.Contains(ui.selected.Text, "milk") || !strings.HasSuffix(ui.selected.Text, "- [x] Berries") {
		t.Fatal("typed replacement", ui.selected.Text)
	}
	e.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != text {
		t.Fatal("undo", ui.selected.Text)
	}
	d.place(strings.Index(text, "Berries"), false)
	e.KeyDown(shift)
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnd})
	e.KeyUp(shift)
	if plain, source := d.rangeMarkdown(); plain != "Berries" || source != "- [x] Berries" {
		t.Fatalf("task copy %q %q", plain, source)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if ui.selected.Text != "## Get **milk**\n\n- [x] " {
		t.Fatal("lost checkbox", ui.selected.Text)
	}
}

func TestSelectTableCell(t *testing.T) {
	const text = "| Name | Price |\n| --- | --- |\n| **Tea** | 5 |"
	ui := selectionWindow(t, text)
	d, e := ui.doc, ui.body
	var cell *richBlock
	for _, obj := range test.LaidOutObjects(d.column) {
		if r, ok := obj.(*richBlock); ok && len(r.runs) > 0 && r.runs[0].Text == "Tea" {
			cell = r
		}
	}
	if cell == nil {
		t.Fatal("missing text cell")
	}
	p := fyne.CurrentApp().Driver().AbsolutePositionForObject(cell)
	dragSelection(t, ui, p.AddXY(2, 12), p.AddXY(50, 12))
	if got := e.SelectedText(); got != "Tea" || d.cell == nil {
		t.Fatalf("selected %q", got)
	}
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
	if strings.Contains(ui.selected.Text, "Tea") || !strings.Contains(ui.selected.Text, "5") || d.cell == nil {
		t.Fatal(ui.selected.Text)
	}
	e.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != text {
		t.Fatal("undo", ui.selected.Text)
	}
}

func TestSelectWrappedRowsAndResize(t *testing.T) {
	line := "**" + strings.Repeat("word ", 30) + "last**"
	text := "Start\n\n" + line + "\n\nEnd"
	ui := selectionWindow(t, text)
	d, e := ui.doc, ui.body
	d.place(2, false)
	end := strings.Index(text, "End")
	label, _ := blockLabel(d.rendered[end].view)
	pos := selectionPoint(t, d, end, end+2)
	label.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary, Modifier: fyne.KeyModifierShift})
	label.Tapped(&fyne.PointEvent{Position: pos.Subtract(fyne.CurrentApp().Driver().AbsolutePositionForObject(label))})
	if _, s := d.rangeMarkdown(); s != text[2:end+2] {
		t.Fatalf("Shift-click %q", s)
	}
	before := len(d.highlights.Objects)
	ui.w.Resize(fyne.NewSize(808, 540))
	if len(d.highlights.Objects) <= before {
		t.Fatal("highlights did not follow wrapping")
	}
	e.TypedRune('z')
	if ui.selected.Text != "Stzd" {
		t.Fatalf("replacement left %q", ui.selected.Text)
	}
}
