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
	task                  *markdown.Block
	cell                  *tableCell
	formatBar, cellBar    *fyne.Container
	diagramBar            *fyne.Container
	diagram               bool
	importing, previewing bool
	background            func(func())
	rendered              map[int]renderedBlock
	ui                    *notesWindow
	scroll                *container.Scroll
	column                *fyne.Container
	source, loading       bool
	gap                   string // Deferred line breaks before the tail insertion point.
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
	rendered  bool
}

func newDocument(ui *notesWindow) *document {
	d := &document{ui: ui, column: container.NewVBox(), background: func(f func()) { go f() }}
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
	d.placeAt(pos, tail, nil)
}

func (d *document) placeAt(pos int, tail bool, target *tableCell) {
	text := d.ui.selected.Text
	pos = min(max(0, pos), len(text))
	d.task, d.cell, d.diagram = nil, nil, false
	d.gap = ""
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
			if text != "" && !strings.HasSuffix(text, "\n") {
				d.gap = "\n"
			}
			// Keep a new paragraph separate from the previous block.
			if len(blocks) > 0 && !strings.HasSuffix(text, "\n\n") {
				switch blocks[len(blocks)-1].Kind {
				case "table", "item", "task", "image":
					d.gap += "\n"
				}
			}
		} else {
			for _, b := range blocks {
				if b.Start <= pos && pos <= b.End && b.Start < b.End {
					d.from, d.to = b.Start, b.End
					switch b.Kind {
					case "mermaid":
						d.diagram = true
					case "task":
						// Keep the checkbox live and edit only its label.
						d.task = &b
						d.from = b.Offset + 2
						if d.from < d.to && (text[d.from] == ' ' || text[d.from] == '\t') {
							d.from++
						}
					case "table":
						d.cell = activeCell(text, b, pos, target)
						if d.cell != nil {
							pos = d.from + d.cell.caret
						}
					}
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
	value := text[d.from:d.to]
	if c := d.cell; c != nil {
		value = c.table.Cells[c.row][c.col]
		if c.row == 0 {
			placeholder = "Heading"
		}
		d.formatBar.Hide()
		d.diagramBar.Hide()
		d.cellBar.Show()
	} else if d.diagram {
		d.formatBar.Hide()
		d.cellBar.Hide()
		d.diagramBar.Show()
	} else {
		d.diagramBar.Hide()
		d.cellBar.Hide()
		d.formatBar.Show()
	}
	e.SetPlaceHolder(placeholder)
	e.SetText(value)
	rows := make([]fyne.CanvasObject, 0, len(blocks)+1)
	entryAdded := false
	views := make(map[int]renderedBlock, len(blocks))
	for _, block := range blocks {
		if d.task != nil && block.Start == d.task.Start {
			rows = append(rows, d.taskRow(block, d.active))
			entryAdded = true
			continue
		}
		if d.cell != nil && block.Start == d.from {
			rows = append(rows, inset(1, 9, 18*float32(block.Depth), 0, d.table(block)))
			entryAdded = true
			continue
		}
		if block.End > d.from && block.Start < d.to {
			continue
		}
		if !entryAdded && block.Start >= d.to && d.gap == "" {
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
	d.loadNextPreview()
}

func (d *document) expand() {
	text := d.ui.selected.Text
	if d.from == 0 && d.to == len(text) {
		return
	}
	pos := d.cursor()
	d.task, d.cell, d.diagram = nil, nil, false
	d.from, d.to, d.gap = 0, len(text), ""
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
	// Keep the cached checkbox state in sync for undo, leaving unrelated
	// image taps and drop targets live while the current entry has focus.
	for key, row := range d.rendered {
		if row.block.Kind == "task" && row.block.Offset == offset {
			row.block.Checked = !row.block.Checked
			d.rendered[key] = row
			break
		}
	}
	d.lastEdit = time.Time{}
	d.ui.focusBody()
}

func (d *document) cursor() int {
	e := d.ui.body
	pos := e.byteOffset()
	if c := d.cell; c != nil {
		return d.from + c.table.SourceOffset(c.row, c.col, pos)
	}
	return d.from + pos
}

func (e *input) byteOffset() int {
	n := e.CursorTextOffset()
	pos := 0
	for n > 0 && pos < len(e.Text) {
		_, size := utf8.DecodeRuneInString(e.Text[pos:])
		pos += size
		n--
	}
	return pos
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
	if c := d.cell; c != nil {
		if c.table.Apply("set", c.row, c.col, value) {
			d.saveTable()
		}
		return
	}
	text := d.ui.selected.Text
	if d.task != nil && d.from == d.task.Offset+2 && value != "" {
		text = text[:d.from] + " " + text[d.from:]
		d.from++
		d.to++
	}
	if d.gap != "" && value != "" {
		text += d.gap
		d.from, d.to = len(text), len(text)
		d.gap = ""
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
	if d.task != nil || d.cell != nil {
		// The entry sits inside a row, potentially in a scrolled table.
		position := fyne.CurrentApp().Driver().AbsolutePositionForObject
		y = position(d.active).Y - position(d.scroll).Y + d.scroll.Offset.Y + e.CursorPosition().Y
		if d.cell != nil {
			d.cell.reveal(d.active)
		}
	}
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
func (d *document) record(next string, rendered bool) {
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
	c := change{at: start, old: strings.Clone(text[start:a]), next: strings.Clone(next[start:b]), rendered: rendered}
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
	if c.rendered && !d.source {
		d.place(len(d.ui.selected.Text), true)
		return
	}
	pos := c.at + len(c.old)
	d.place(pos, pos == len(d.ui.selected.Text) && strings.Contains(c.old, "\n"))
	d.reveal()
}

func (d *document) finishBlock() {
	if !d.source && !d.loading && (d.ui.body.Text != "" || d.task != nil || d.cell != nil) {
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
	e.shift = false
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
	if d.cell != nil {
		if !d.cellKey(key.Name, e.shift) {
			e.Entry.TypedKey(key)
		}
		return
	}
	if !e.shift && (key.Name == fyne.KeyReturn || key.Name == fyne.KeyEnter) && d.format("enter") {
		return
	}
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
		if d.gap != "" {
			d.place(len(strings.TrimSuffix(text, "\n")), false)
			return true
		}
		from := d.from
		if d.task != nil {
			if key == fyne.KeyBackspace {
				return d.format("checklist")
			}
			from = d.task.Start
			if from == 0 {
				return true
			}
		}
		if key == fyne.KeyBackspace {
			d.expand()
			e.Entry.TypedKey(&fyne.KeyEvent{Name: key})
			d.place(d.cursor(), false)
			return true
		}
		pos := from - 1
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
