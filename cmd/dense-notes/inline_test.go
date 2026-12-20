package main

import (
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestLiveInlineEditing(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e := ui.body
	var tools []string
	for _, obj := range ui.doc.formatBar.Objects {
		if b, ok := obj.(*widget.Button); ok {
			tools = append(tools, b.Text)
		}
	}
	if !slices.Equal(tools, []string{"Checklist", "Table"}) {
		t.Fatal(tools)
	}
	test.Type(e, "_foo")
	if e.Text != "_foo" {
		t.Fatal("hid unmatched marker")
	}
	test.Type(e, "_ and *bar* **bold** ~~gone~~ `code`")
	if e.Text != "foo and bar bold gone code" || !e.live.active() || !e.live.cursor.Visible() || ui.w.Canvas().Focused() != e {
		t.Fatalf("inactive styled entry: %q", e.Text)
	}
	styles := map[string]fyne.TextStyle{}
	for _, g := range e.live.pieces {
		styles[g.text.Text] = g.text.TextStyle
	}
	if !styles["foo"].Italic || styles["foo"].Bold || !styles["bar"].Bold || styles["bar"].Italic ||
		!styles["bold"].Bold || !styles["gone"].Strikethrough || !styles["code"].Monospace {
		t.Fatalf("actual glyph styles: %+v", styles)
	}
	p := e.live.pieces[0]
	click := &desktop.MouseEvent{Button: desktop.MouseButtonPrimary}
	click.Position = fyne.NewPos(p.x(1), p.pos.Y+5)
	e.MouseDown(click)
	e.MouseUp(click)
	e.TypedRune('界')
	if !strings.HasPrefix(ui.selected.Text, "_f界oo_") || e.byteOffset() != len("f界") {
		t.Fatalf("edit moved caret %d %q", e.byteOffset(), ui.selected.Text)
	}
	e.selectBytes(0, len("f界oo and bar "))
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
	if ui.selected.Text != "**bold** ~~gone~~ `code`" || e.Text != "bold gone code" {
		t.Fatalf("delete across styles: %q %q", ui.selected.Text, e.Text)
	}
	ui.toggleSource()
	if e.Text != ui.selected.Text || e.live.active() {
		t.Fatal("source mode lost markup")
	}
}

func TestLiveBlockStyles(t *testing.T) {
	ui, _ := testWindow(t)
	// The test driver runs fyne.Do inline, including on the diagram worker.
	ui.doc.background = func(f func()) { f() }
	ui.create()
	ui.focusBody()
	e := ui.body
	enter := func() { e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn}) }
	test.Type(e, "## Heading")
	if e.Text != "Heading" || !e.live.active() || !e.live.pieces[0].text.TextStyle.Bold {
		t.Fatal("heading did not render", e.Text)
	}
	enter()
	test.Type(e, "Paragraph")
	enter()
	test.Type(e, "- [ ] *task*")
	if e.Text != "task" || ui.doc.marker == nil || ui.doc.marker.Kind != "task" || !e.live.active() {
		t.Fatalf("checklist %q %q", e.Text, ui.selected.Text)
	}
	enter()
	test.Type(e, "_next_")
	if e.Text != "next" || !strings.HasSuffix(ui.selected.Text, "- [ ] **task**\n- [ ] _next_") {
		t.Fatal(ui.selected.Text)
	}
	ui.create()
	tapTool(t, ui, "Table")
	enter()
	test.Type(e, "*cell*")
	if e.Text != "cell" || !e.live.active() || !strings.Contains(ui.selected.Text, "**cell**") {
		t.Fatalf("cell formatting lost %q in %q", e.Text, ui.selected.Text)
	}
	e.setCursor(1)
	e.TypedRune('o')
	if !strings.Contains(ui.selected.Text, "**coell**") {
		t.Fatal(ui.selected.Text)
	}
	ui.create()
	ui.focusBody()
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent("paste")
	e.paste(clip, "<strong>paste</strong>")
	e.TypedRune('!')
	if e.Text != "paste!" || ui.selected.Text != "**paste**!" {
		t.Fatalf("paste moved to new paragraph %q", ui.selected.Text)
	}
	for _, language := range []string{"go", "mermaid"} {
		ui.create()
		ui.focusBody()
		test.Type(e, "```"+language)
		enter()
		test.Type(e, "_literal_ *text*")
		if e.live.active() || !strings.Contains(e.Text, "_literal_ *text*") {
			t.Fatalf("rewrote %s source: %q", language, e.Text)
		}
		enter()
		test.Type(e, "```")
		enter()
		test.Type(e, "_styled_")
		if e.Text != "styled" || !e.live.active() {
			t.Fatalf("stayed in %s after closing the fence: %q", language, e.Text)
		}
	}
}

func TestTypedStarUndoAndEnter(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e, d := ui.body, ui.doc
	const prefix, label, suffix = "Tea ", "Früh🍵", " now\nThen"
	d.store(prefix + suffix)
	d.place(len(prefix), false)
	test.Type(e, "*"+label)
	if e.Text != prefix+"*"+label+suffix {
		t.Fatalf("hid unfinished marker in %q", e.Text)
	}
	e.TypedRune('*')
	checkBold := func() {
		t.Helper()
		want := prefix + "**" + label + "**"
		if ui.selected.Text != want+suffix || d.cursor() != len(want) ||
			e.Text != prefix+label+suffix || e.byteOffset() != len(prefix+label) {
			t.Fatalf("got %q at %d (%q at %d)", ui.selected.Text, d.cursor(), e.Text, e.byteOffset())
		}
	}
	checkBold()
	e.TypedShortcut(&fyne.ShortcutUndo{})
	if ui.selected.Text != prefix+"*"+label+suffix || d.cursor() != len(prefix+"*"+label) {
		t.Fatalf("undo gave %q at %d", ui.selected.Text, d.cursor())
	}
	e.TypedShortcut(&fyne.ShortcutRedo{})
	checkBold()
	e.setCursor(len(prefix + "Früh"))
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if ui.selected.Text != prefix+"**Früh**\n**🍵**"+suffix || d.cursor() != len(prefix+"**Früh**\n") {
		t.Fatalf("Enter gave %q at %d", ui.selected.Text, d.cursor())
	}
}

func TestTypedStarAndMarkdown(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e := ui.body
	test.Type(e, "*one* **two** ***three*** _four_ ")
	if ui.selected.Text != "**one** **two** ***three*** _four_ " || e.Text != "one two three four " {
		t.Fatalf("typed %q gave %q", ui.selected.Text, e.Text)
	}
	clip := fyne.CurrentApp().Clipboard()
	clip.SetContent("*pasted*")
	e.paste(clip, "")
	if ui.selected.Text != "**one** **two** ***three*** _four_ *pasted*" || e.Text != "one two three four pasted" {
		t.Fatalf("paste gave %q (%q)", ui.selected.Text, e.Text)
	}
	styles := make(map[string]fyne.TextStyle)
	for _, g := range e.live.pieces {
		styles[g.text.Text] = g.text.TextStyle
	}
	if !styles["one"].Bold || !styles["two"].Bold || !styles["three"].Bold || !styles["three"].Italic ||
		!styles["four"].Italic || !styles["pasted"].Italic || styles["pasted"].Bold {
		t.Fatalf("glyph styles: %+v", styles)
	}
	test.Type(e, " *partial")
	clip.SetContent("*")
	e.paste(clip, "")
	if !strings.HasSuffix(ui.selected.Text, "*pasted* *partial*") {
		t.Fatalf("pasting a closing star triggered the shortcut: %q", ui.selected.Text)
	}
	ui.toggleSource()
	test.Type(e, " *source*")
	if !strings.HasSuffix(ui.selected.Text, "*partial* *source*") || e.Text != ui.selected.Text {
		t.Fatalf("source mode rewrote %q", ui.selected.Text)
	}
}

func TestTypedStarKeepsLiteralText(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e := ui.body
	const text = "`*literal*` and \\*escaped\\*"
	test.Type(e, text)
	if ui.selected.Text != text || e.Text != "*literal* and \\*escaped\\*" {
		t.Fatalf("literal Markdown changed to %q (visible %q)", ui.selected.Text, e.Text)
	}
	test.Type(e, " *bold*")
	if ui.selected.Text != text+" **bold**" {
		t.Fatalf("closing backtick failed to restore bold typing: %q", ui.selected.Text)
	}
}

func TestTypedOpeningStar(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.focusBody()
	e := ui.body
	test.Type(e, "label*")
	e.setCursor(0)
	e.TypedRune('*')
	if e.Text != "label" || ui.selected.Text != "**label**" || e.byteOffset() != 0 {
		t.Fatalf("opening marker gave %q, visible %q at %d", ui.selected.Text, e.Text, e.byteOffset())
	}
	test.Type(e, "Before ")
	if ui.selected.Text != "Before **label**" {
		t.Fatalf("typing before a styled span changed it to %q", ui.selected.Text)
	}
}
