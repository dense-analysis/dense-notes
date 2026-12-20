package main

import (
	"image/color"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"dense.notes/packages/markdown"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// A single native entry moves between rendered blocks. The source of truth
// remains the complete Markdown note, including invisible separators and any
// reference definitions. All document positions are UTF-8 byte offsets.
type document struct {
	active                *fyne.Container
	rendered              map[int]renderedBlock
	ui                    *notesWindow
	scroll                *container.Scroll
	column                *fyne.Container
	source, loading, tail bool
	from, to, originalEnd int
	undoStack, redoStack  []change
	lastEdit              time.Time
}

type renderedBlock struct {
	block markdown.Block
	view  fyne.CanvasObject
}

type change struct {
	at        int
	old, next string
	checkbox  bool
}

func newDocument(ui *notesWindow) *document {
	d := &document{ui: ui, column: container.NewVBox()}
	ui.body = ui.input()
	e := ui.body
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.doc = d
	e.SetMinRowsVisible(1)
	e.OnChanged = d.changed
	page := &clickArea{content: inset(10, 25, 14, 12, d.column)}
	page.click = func(fyne.Position) {
		if !d.source {
			d.place(len(ui.selected.Text), true)
		} else {
			e.setCursor(len(e.Text))
		}
		ui.focusBody()
		d.reveal()
	}
	page.ExtendBaseWidget(page)
	d.scroll = container.NewVScroll(page)
	wheel := &pageWheel{page: d.scroll}
	wheel.ExtendBaseWidget(wheel)
	d.active = container.NewStack(e, wheel)
	return d
}

func (d *document) reset() {
	d.undoStack, d.redoStack = nil, nil
	d.rendered = nil
	d.lastEdit = time.Time{}
	if d.source {
		d.place(0, false)
	} else {
		d.place(len(d.ui.selected.Text), true)
	}
	d.scroll.ScrollToTop()
}

// The last empty row is an insertion point, not a change to the file.
// Defer writing its newline until the first character actually arrives.
func (d *document) place(pos int, tail bool) {
	text := d.ui.selected.Text
	pos = min(max(0, pos), len(text))
	d.tail = tail && !d.source && len(text) > 0 && !strings.HasSuffix(text, "\n")
	var blocks []markdown.Block
	d.from, d.to = 0, len(text)
	if !d.source {
		blocks = markdown.Parse(text)
		d.from = strings.LastIndexByte(text[:pos], '\n') + 1
		d.to = len(text)
		if end := strings.IndexByte(text[pos:], '\n'); end >= 0 {
			d.to = pos + end
		}
		if tail {
			d.from, d.to = len(text), len(text)
		} else {
			for _, b := range blocks {
				if b.Start <= pos && pos <= b.End && b.Start < b.End {
					d.from, d.to = b.Start, b.End
					break
				}
			}
		}
	}
	d.mount(text, pos, blocks)
}

func (d *document) mount(text string, pos int, blocks []markdown.Block) {
	d.loading = true
	defer func() { d.loading = false }()
	e := d.ui.body
	d.originalEnd = d.to
	if e.SelectedText() != "" {
		e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	}
	e.CursorColumn, e.CursorRow = 0, 0
	placeholder := ""
	if text == "" {
		placeholder = "Write in Markdown…"
	}
	e.SetPlaceHolder(placeholder)
	e.SetText(text[d.from:d.to])
	rows := make([]fyne.CanvasObject, 0, len(blocks)+1)
	entryAdded := false
	views := make(map[int]renderedBlock, len(blocks))
	for _, block := range blocks {
		if block.End > d.from && block.Start < d.to {
			continue
		}
		if !entryAdded && block.Start >= d.to && !d.tail {
			rows = append(rows, d.active)
			entryAdded = true
		}
		cached, ok := d.rendered[block.Start]
		if !ok || !reflect.DeepEqual(cached.block, block) {
			cached = renderedBlock{block, d.renderBlock(block)}
		}
		views[block.Start] = cached
		rows = append(rows, cached.view)
	}
	if !entryAdded {
		rows = append(rows, d.active)
	}
	d.rendered = views
	d.column.Objects = rows
	d.scroll.Refresh()
	e.setCursor(pos - d.from)
}

func (d *document) expand() {
	text := d.ui.selected.Text
	if d.from == 0 && d.to == len(text) {
		return
	}
	pos := d.cursor()
	d.from, d.to, d.tail = 0, len(text), false
	d.mount(text, pos, nil)
}

// A click on a downstream block was measured before the live edit. Only
// positions after the old span need adjusting when the active entry grows.
func (d *document) position(offset int) int {
	if offset >= d.originalEnd {
		offset += d.to - d.originalEnd
	}
	return offset
}

func (d *document) edit(offset int) {
	pos := min(d.position(offset), len(d.ui.selected.Text))
	for pos > 0 && pos < len(d.ui.selected.Text) && !utf8.RuneStart(d.ui.selected.Text[pos]) {
		pos--
	}
	d.place(pos, false)
	d.ui.focusBody()
	d.reveal()
}

func (d *document) toggle(offset int) {
	text := d.ui.selected.Text
	next := markdown.Toggle(text, d.position(offset))
	d.record(next, true)
	d.rendered = nil
	d.lastEdit = time.Time{}
	d.ui.focusBody()
}

func (d *document) cursor() int {
	e := d.ui.body
	n := e.CursorTextOffset()
	pos := 0
	for n > 0 && pos < len(e.Text) {
		_, size := utf8.DecodeRuneInString(e.Text[pos:])
		pos += size
		n--
	}
	return d.from + pos
}

// Convert a source byte offset to Fyne's wrapped visual row and rune column.
// CursorTextOffset accounts for word wrapping and line endings at this width.
func (e *input) setCursor(offset int) {
	target := utf8.RuneCountInString(e.Text[:min(len(e.Text), max(0, offset))])
	e.CursorRow, e.CursorColumn = 0, 0
	for row := 1; row <= target; row++ {
		e.CursorRow = row
		start := e.CursorTextOffset()
		if start == 0 || start > target {
			e.CursorRow--
			break
		}
	}
	e.CursorColumn = max(0, target-e.CursorTextOffset())
	e.Refresh()
}

func (d *document) changed(value string) {
	if d.loading || d.ui.loading {
		return
	}
	text := d.ui.selected.Text
	if d.tail && value != "" {
		text += "\n"
		d.from++
		d.to++
		d.tail = false
	}
	next := text[:d.from] + value + text[d.to:]
	d.to = d.from + len(value)
	d.record(next, false)
}

func (d *document) afterPaste() {
	pos := d.cursor()
	d.place(pos, pos == len(d.ui.selected.Text))
	d.reveal()
}

func (d *document) reveal() {
	e := d.ui.body
	if d.loading || d.scroll.Size().Height <= 0 {
		return
	}
	y := 10 + d.active.Position().Y + e.CursorPosition().Y
	top := d.scroll.Offset.Y
	if y < top {
		top = y - 8
	}
	if y+30 > top+d.scroll.Size().Height {
		top = y + 30 - d.scroll.Size().Height
	}
	if top != d.scroll.Offset.Y {
		d.scroll.ScrollToOffset(fyne.NewPos(0, max(0, top)))
	}
}

// Keep a compact undo history across block changes, checkbox taps and
// source toggles. Switching the native entry's text clears its private undo.
func (d *document) record(next string, checkbox bool) {
	text := d.ui.selected.Text
	if next == text {
		return
	}
	start := 0
	for start < len(text) && start < len(next) && text[start] == next[start] {
		start++
	}
	for start > 0 && start < len(text) && !utf8.RuneStart(text[start]) {
		start--
	}
	a, b := len(text), len(next)
	for a > start && b > start && text[a-1] == next[b-1] {
		a--
		b--
	}
	for a < len(text) && !utf8.RuneStart(text[a]) {
		a++
		b++
	}
	c := change{at: start, old: strings.Clone(text[start:a]), next: strings.Clone(next[start:b]), checkbox: checkbox}
	merged := false
	if n := len(d.undoStack); n > 0 && time.Since(d.lastEdit) < 750*time.Millisecond && c.old == "" && utf8.RuneCountInString(c.next) == 1 && c.next != "\n" {
		last := &d.undoStack[n-1]
		if last.next != "" && last.at+len(last.next) == start && !strings.Contains(last.next, "\n") {
			last.next += c.next
			merged = true
		}
	}
	if !merged {
		if len(d.undoStack) >= 150 {
			d.undoStack = d.undoStack[1:]
		}
		d.undoStack = append(d.undoStack, c)
	}
	d.lastEdit = time.Now()
	d.redoStack = nil
	d.store(next)
}

func (d *document) store(text string) {
	d.ui.selected.Text = text
	d.ui.save()
	d.ui.updateStats()
}

func (d *document) undo(redo bool) {
	src, dst := &d.undoStack, &d.redoStack
	if redo {
		src, dst = dst, src
	}
	if len(*src) == 0 {
		return
	}
	c := (*src)[len(*src)-1]
	*src = (*src)[:len(*src)-1]
	*dst = append(*dst, c)
	if redo {
		c.old, c.next = c.next, c.old
	}
	text := d.ui.selected.Text
	d.store(text[:c.at] + c.old + text[c.at+len(c.next):])
	d.lastEdit = time.Time{}
	if c.checkbox && !d.source {
		d.place(len(d.ui.selected.Text), true)
		return
	}
	pos := c.at + len(c.old)
	d.place(pos, pos == len(d.ui.selected.Text) && strings.Contains(c.old, "\n"))
	d.reveal()
}

func (d *document) finishBlock() {
	if !d.source && !d.loading && d.ui.body.Text != "" {
		d.place(len(d.ui.selected.Text), true)
	}
}

func (e *input) FocusGained() {
	e.Entry.FocusGained()
	if e.onFocus != nil {
		e.onFocus()
	}
}

func (e *input) FocusLost() {
	e.Entry.FocusLost()
	if e.onBlur != nil {
		e.onBlur()
	}
}

// Grow the entry to its actual wrapped content. Only the page scrolls, so
// the wheel and keyboard work the same over active and formatted blocks.
func (e *input) CreateRenderer() fyne.WidgetRenderer {
	r := e.Entry.CreateRenderer()
	if e.doc != nil {
		for _, object := range r.Objects() {
			switch part := object.(type) {
			case *container.Scroll:
				e.inner = part.Content
			case *canvas.Rectangle:
				// Hide the usual input box around the active paragraph while leaving
				// the native caret and selection in the scrolling content intact.
				part.Hide()
			}
		}
	}
	return r
}

func (e *input) MinSize() fyne.Size {
	size := e.Entry.MinSize()
	if e.inner != nil {
		size.Height = max(size.Height, e.inner.MinSize().Height+2*e.Theme().Size(theme.SizeNameInputBorder))
	}
	return size
}

func (e *input) TypedRune(r rune) {
	e.Entry.TypedRune(r)
	if e.doc != nil {
		e.doc.reveal()
	}
}

func (e *input) TypedKey(key *fyne.KeyEvent) {
	if e.doc == nil {
		e.Entry.TypedKey(key)
		return
	}
	d := e.doc
	defer d.reveal()
	if !d.source && e.SelectedText() == "" && d.crossBlock(key.Name) {
		return
	}
	e.Entry.TypedKey(key)
	if !d.source && (key.Name == fyne.KeyReturn || key.Name == fyne.KeyEnter) {
		d.place(d.cursor(), false)
	}
}

func (d *document) crossBlock(key fyne.KeyName) bool {
	text, e := d.ui.selected.Text, d.ui.body
	switch key {
	case fyne.KeyEscape:
		d.place(len(text), true)
		return true
	case fyne.KeyUp, fyne.KeyLeft, fyne.KeyBackspace:
		if e.CursorRow != 0 || (key != fyne.KeyUp && e.CursorColumn != 0) || d.from == 0 {
			return false
		}
		if d.tail {
			d.place(len(text), false)
			return true
		}
		if key == fyne.KeyBackspace {
			d.expand()
			e.Entry.TypedKey(&fyne.KeyEvent{Name: key})
			d.place(d.cursor(), false)
			return true
		}
		pos := d.from - 1
		if key == fyne.KeyUp {
			pos = columnAt(text, strings.LastIndexByte(text[:pos], '\n')+1, e.CursorColumn)
		}
		d.place(pos, false)
		return true
	case fyne.KeyDown, fyne.KeyRight, fyne.KeyDelete:
		if d.to == len(text) {
			return false
		}
		if key == fyne.KeyDown {
			old := e.CursorRow
			e.CursorRow++
			next := e.CursorTextOffset() - e.CursorColumn
			e.CursorRow = old
			if next > 0 {
				return false
			}
			d.place(columnAt(text, d.to+1, e.CursorColumn), false)
			return true
		}
		if d.cursor() != d.to {
			return false
		}
		if key == fyne.KeyDelete {
			d.expand()
			e.Entry.TypedKey(&fyne.KeyEvent{Name: key})
			d.place(d.cursor(), false)
			return true
		}
		d.place(d.to+1, false)
		return true
	}
	return false
}

func columnAt(text string, start, column int) int {
	for i, r := range text[start:] {
		if column == 0 || r == '\n' {
			return start + i
		}
		column--
	}
	return len(text)
}

// Keep the insertion cursor over the page margins too.
type clickArea struct {
	widget.BaseWidget
	content fyne.CanvasObject
	click   func(fyne.Position)
}

func (w *clickArea) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(w.content) }
func (w *clickArea) Cursor() desktop.Cursor              { return desktop.TextCursor }
func (w *clickArea) Tapped(event *fyne.PointEvent)       { w.click(event.Position) }

// Fyne sends wheel events to the innermost scroller, even when the native
// entry has expanded to fit. Forward them to the same page as all other rows.
type pageWheel struct {
	widget.BaseWidget
	page *container.Scroll
}

func (w *pageWheel) Scrolled(event *fyne.ScrollEvent) { w.page.Scrolled(event) }
func (w *pageWheel) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}
