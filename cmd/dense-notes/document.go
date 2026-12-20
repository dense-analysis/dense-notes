package main

import (
	"image/color"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"dense.notes/packages/clipboard"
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
	activeRow             fyne.CanvasObject
	imageLine             *canvas.Rectangle
	active                *fyne.Container
	span                  *textRange
	dragAnchor            *int
	highlights            *fyne.Container
	writeHTML             func(string, string) error
	writeImage            func(string, string, []byte) error
	marker                *markdown.Block
	heading               *headingSequence
	inline                *markdown.Rich
	typingStar            bool
	literal               bool
	cell                  *tableCell
	formatBar, cellBar    *fyne.Container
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

// The end of a note can scroll several lines above the status bar. Keep
// this inside the clickable page, independent of the Markdown and undo.
const noteBottomPadding float32 = 96

func newDocument(ui *notesWindow) *document {
	d := &document{ui: ui, column: container.NewVBox(), background: func(f func()) { go f() }}
	ui.body = ui.input()
	e := ui.body
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.doc = d
	e.SetMinRowsVisible(1)
	e.OnChanged = d.changed
	d.writeHTML = clipboard.WriteHTML
	d.writeImage = clipboard.WriteImage
	d.highlights = container.NewWithoutLayout()
	d.imageLine = canvas.NewRectangle(blue)
	d.imageLine.Hide()
	page := &clickArea{content: container.New(notePageLayout{d},
		inset(10, noteBottomPadding, 14, 12, d.column),
		inset(10, noteBottomPadding, 14, 12, d.highlights),
		container.NewWithoutLayout(d.imageLine),
	)}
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
	d.active = d.withPageWheel(e, nil)
	drag := &textDragArea{entry: e}
	drag.ExtendBaseWidget(drag)
	d.active.Add(drag)
	return d
}

func (d *document) reset() {
	d.dragAnchor = nil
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

var activePrefix = regexp.MustCompile(`^[ \t]*(?:[-+*]|[0-9]{1,9}[.)]|#{1,6})(?:[ \t]+|$)`)

// The last empty row is an insertion point, not a change to the file.
// Defer writing its newline until the first character actually arrives.
func (d *document) place(pos int, tail bool) {
	d.placeAt(pos, tail, nil)
}

func (d *document) placeAt(pos int, tail bool, target *tableCell) {
	text := d.ui.selected.Text
	pos = min(max(0, pos), len(text))
	d.marker, d.cell = nil, nil
	d.gap = ""
	d.literal = d.source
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
					case "code", "image", "rule", "mermaid":
						d.literal = true
					case "item", "heading":
						if prefix := activePrefix.FindString(text[b.Start:b.End]); prefix != "" {
							d.marker = &b
							d.from += len(prefix)
						}
					case "task":
						// Keep the checkbox live and edit only its label.
						d.marker = &b
						d.from = b.Offset + 2
						if d.from < d.to && (text[d.from] == ' ' || text[d.from] == '\t') {
							d.from++
						}
					case "table":
						d.cell = activeCell(text, b, pos, target)
						d.literal = d.cell == nil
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
	d.heading = nil
	d.clearRange()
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
		d.cellBar.Show()
	} else {
		d.cellBar.Hide()
		d.formatBar.Show()
	}
	d.inline = nil
	if !d.literal {
		d.inline = markdown.Inline(value)
		value = d.inline.Text
		pos = d.from + d.inline.VisibleOffset(max(0, pos-d.from))
	}
	e.SetPlaceHolder(placeholder)
	e.SetText(value)
	rows := make([]fyne.CanvasObject, 0, len(blocks)+1)
	last := -1
	add := func(start, end int, row fyne.CanvasObject) {
		if space := d.blankLines(text, last, start); space != nil {
			rows = append(rows, space)
		}
		rows = append(rows, row)
		last = end
	}
	entryAdded := false
	views := make(map[int]renderedBlock, len(blocks))
	previews := pictureRows(d.column.Objects, d.rendered)
	d.activeRow = d.active
	for _, block := range blocks {
		if d.marker != nil && block.Start == d.marker.Start {
			var row fyne.CanvasObject = d.active
			switch block.Kind {
			case "task":
				row = d.taskRow(block, row)
			case "item":
				row = d.itemRow(block, row)
			case "heading":
				row = inset(9, 3, 18*float32(block.Depth), 0, row)
			}
			add(block.Start, block.End, row)
			d.activeRow = row
			entryAdded = true
			continue
		}
		if d.cell != nil && block.Start == d.from {
			d.activeRow = inset(1, 9, 18*float32(block.Depth), 0, d.table(block))
			add(block.Start, block.End, d.activeRow)
			entryAdded = true
			continue
		}
		if block.End > d.from && block.Start < d.to {
			continue
		}
		if !entryAdded && block.Start >= d.to && d.gap == "" {
			add(d.from, d.to, d.active)
			entryAdded = true
		}
		cached, ok := d.rendered[block.Start]
		if block.Kind == "image" || block.Kind == "mermaid" {
			p := previews.take(block)
			ok = p != nil
			cached = renderedBlock{block, p}
		}
		if !ok || !reflect.DeepEqual(cached.block, block) {
			cached = renderedBlock{block, d.renderBlock(block)}
		}
		views[block.Start] = cached
		add(block.Start, block.End, cached.view)
	}
	if !entryAdded {
		add(d.from, d.to, d.active)
	} else if space := d.blankLines(text, last, len(text)); space != nil {
		rows = append(rows, space)
	}
	d.rendered = views
	d.column.Objects = rows
	d.scroll.Refresh()
	e.setCursor(pos - d.from)
	d.loadNextPreview()
}

// The parser omits blank lines between blocks. Give the whole gap one
// clickable surface, so each Enter moves the caret and the following text
// down a line even when there is no Markdown block for the new line.
func (d *document) blankLines(text string, previous, next int) fyne.CanvasObject {
	start := 0
	if previous >= 0 {
		if next <= previous {
			return nil
		}
		// The first line break terminates the row we already displayed.
		i := strings.IndexByte(text[previous:next], '\n')
		if i < 0 {
			return nil
		}
		start = previous + i + 1
	}
	if start >= next {
		return nil
	}
	gap := text[start:next]
	lines := strings.Count(gap, "\n")
	if lines == 0 || strings.TrimSpace(gap) != "" {
		return nil
	}
	height := fyne.MeasureText("M", theme.TextSize(), fyne.TextStyle{}).Height
	space := canvas.NewRectangle(color.Transparent)
	space.SetMinSize(fyne.NewSize(1, float32(lines)*height))
	area := &clickArea{content: space}
	area.blankAt = func(y float32) int {
		offset := start
		for i := min(lines-1, int(y/height)); i > 0; i-- {
			offset += strings.IndexByte(text[offset:next], '\n') + 1
		}
		return offset
	}
	area.click = func(p fyne.Position) { d.edit(area.blankAt(p.Y)) }
	area.ExtendBaseWidget(area)
	return area
}

func (d *document) expand() {
	text := d.ui.selected.Text
	if d.from == 0 && d.to == len(text) {
		return
	}
	pos := d.cursor()
	d.marker, d.cell = nil, nil
	d.from, d.to, d.gap = 0, len(text), ""
	// Selecting across blocks must not turn off live formatting for
	// the text that replaces the selection.
	d.literal = d.source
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

func (d *document) toggle(offset int, checked bool) {
	text := d.ui.selected.Text
	next := markdown.Toggle(text, d.position(offset))
	d.record(next, true)
	if d.marker != nil && d.marker.Kind == "task" && d.marker.Offset == offset {
		d.marker.Checked = checked
		d.ui.body.Refresh()
	}
	// Keep the cached checkbox state in sync for undo, leaving unrelated
	// image taps and drop targets live while the current entry has focus.
	for key, row := range d.rendered {
		if row.block.Kind == "task" && row.block.Offset == offset {
			row.block.Checked = checked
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
	if d.inline != nil {
		pos = d.inline.SourceOffset(pos)
	}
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
	e.locate(offset)
	e.Refresh()
}

func (e *input) locate(offset int) {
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
}

func (d *document) changed(value string) {
	if d.loading || d.ui.loading {
		return
	}
	if d.inline == nil {
		d.saveEntry(value)
		return
	}
	replace := d.inline.Replace
	if d.typingStar {
		replace = d.inline.TypeStar
	}
	edit := replace(value, d.ui.body.byteOffset())
	d.saveEntry(edit.Text)
	if d.cell == nil && d.newMarker(edit) {
		d.place(d.from+edit.End, false)
		return
	}
	d.applyInline(edit)
}

func (d *document) newMarker(edit markdown.Edit) bool {
	if d.marker != nil {
		if d.marker.Kind != "item" {
			return false
		}
		switch edit.Text {
		case "[ ] ", "[x] ", "[X] ":
			return true
		}
		return false
	}
	// GFM can treat an empty list item as part of a preceding paragraph
	// until the first character of the label has been typed.
	line := edit.Text[:edit.End]
	line = line[strings.LastIndexByte(line, '\n')+1:]
	prefix := activePrefix.FindString(line)
	return strings.HasSuffix(prefix, " ") && utf8.RuneCountInString(line[len(prefix):]) <= 1
}

func (d *document) selectSource(start, end int) {
	if d.inline != nil {
		start, end = d.inline.VisibleOffset(start), d.inline.VisibleOffset(end)
	}
	d.ui.body.selectBytes(start, end)
}

// Applying a completed pair of markers only updates the active field. Keep
// the rest of the note mounted and retain the caret in the visible text.
func (d *document) applyInline(edit markdown.Edit) {
	d.inline = markdown.Inline(edit.Text)
	e := d.ui.body
	if e.Text != d.inline.Text || edit.Start != edit.End {
		d.loading = true
		e.SetText(d.inline.Text)
		d.selectSource(edit.Start, edit.End)
		d.loading = false
	}
}

func (d *document) saveEntry(value string) {
	if c := d.cell; c != nil {
		if c.table.Apply("set", c.row, c.col, value) {
			d.saveTable()
		}
		return
	}
	text := d.ui.selected.Text
	if d.marker != nil && d.marker.Kind == "task" && d.from == d.marker.Offset+2 && value != "" {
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
	height := d.scroll.Size().Height
	if d.loading || height <= 0 {
		return
	}
	y := 10 + d.active.Position().Y + e.CursorPosition().Y
	if d.marker != nil || d.cell != nil {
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
	// Leave room for the next line. On short windows, prioritize the
	// current line and limit the space below it to a fifth of the view.
	bottom := y + min(height, 30+min(noteBottomPadding, height/5))
	if bottom > top+height {
		top = bottom - height
	}
	if top != d.scroll.Offset.Y {
		d.scroll.ScrollToOffset(fyne.NewPos(0, max(0, top)))
	}
}

// Keep a compact undo history across block changes, checkbox taps and
// source toggles. Switching the native entry's text clears its private undo.
func (d *document) record(next string, rendered bool) {
	d.heading = nil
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
		d.pushUndo(c)
	}
	d.lastEdit = time.Now()
	d.redoStack = nil
	d.store(next)
}

func (d *document) pushUndo(c change) {
	if len(d.undoStack) >= 150 {
		d.undoStack = d.undoStack[1:]
	}
	d.undoStack = append(d.undoStack, c)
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
	if !d.source && !d.loading && (d.ui.body.Text != "" || d.marker != nil || d.cell != nil) {
		d.place(len(d.ui.selected.Text), true)
	}
}

func (e *input) FocusGained() {
	e.focused = true
	e.Entry.FocusGained()
	if e.onFocus != nil {
		e.onFocus()
	}
}

func (e *input) FocusLost() {
	if e.doc != nil {
		e.doc.heading = nil
	}
	e.focused = false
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
		e.live = newLiveRenderer(e, r)
		return e.live
	}
	return r
}

func (e *input) MinSize() fyne.Size {
	size := e.Entry.MinSize()
	if e.live != nil && e.live.active() {
		size.Height = max(size.Height, e.live.label.MinSize().Height)
	} else if e.inner != nil {
		size.Height = max(size.Height, e.inner.MinSize().Height+2*e.Theme().Size(theme.SizeNameInputBorder))
	}
	return size
}

func (e *input) TypedRune(r rune) {
	if e.doc != nil && e.doc.editRange() {
		d := e.doc
		defer func() { d.place(d.cursor(), false); d.reveal() }()
	}
	if e.doc != nil && e.doc.retypeHeading(r) {
		e.doc.reveal()
		return
	}
	// Entry delivers OnChanged synchronously. Only a typed star
	// is a shortcut. Pasted or loaded Markdown keeps its original meaning.
	if e.doc != nil && r == '*' && e.doc.inline != nil {
		e.doc.typingStar = true
		defer func() { e.doc.typingStar = false }()
	}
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
	// Modifiers such as Ctrl for wheel zoom must not scroll the page to
	// an off-screen caret. TypedRune reveals printable edits separately.
	switch key.Name {
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown, fyne.KeyHome, fyne.KeyEnd,
		fyne.KeyPageUp, fyne.KeyPageDown, fyne.KeyDelete, fyne.KeyBackspace, fyne.KeyTab,
		fyne.KeyEscape, fyne.KeyEnter, fyne.KeyReturn:
		defer d.reveal()
		d.heading = nil
	}
	if d.selectKey(key) {
		return
	}
	switch key.Name {
	case fyne.KeyReturn, fyne.KeyEnter:
		d.editRange()
	case fyne.KeyDelete, fyne.KeyBackspace, fyne.KeyTab:
		if d.editRange() {
			defer func() { d.place(d.cursor(), false) }()
		}
	}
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

// Removing a line break should not mount the entire note as a text
// field first. That discards every preview and also exposes hidden markup.
func (d *document) joinLine(at int) bool {
	text := d.ui.selected.Text
	// Delete approaches CRLF from its left, Backspace from its right.
	if at >= 0 && at < len(text) && text[at] == '\r' {
		at++
	}
	if at < 0 || at >= len(text) || text[at] != '\n' {
		return false
	}
	end := at + 1
	if at > 0 && text[at-1] == '\r' {
		at--
	}
	// Join matching spans when Enter split styled text across blocks.
	if at > 0 && end < len(text) && text[at-1] == text[end] && strings.ContainsRune("*_`~", rune(text[end])) {
		rich := markdown.Inline(text)
		left, right := rich.VisibleOffset(at), rich.VisibleOffset(end)
		edit := rich.Replace(rich.Text[:left]+rich.Text[right:], left)
		d.record(edit.Text, false)
		d.place(edit.End, false)
	} else {
		d.record(text[:at]+text[end:], false)
		d.place(at, false)
	}
	d.reveal()
	return true
}

func (d *document) crossBlock(key fyne.KeyName) bool {
	text, e := d.ui.selected.Text, d.ui.body
	switch key {
	case fyne.KeyEscape:
		d.place(len(text), true)
		return true
	case fyne.KeyUp, fyne.KeyDown, fyne.KeyHome, fyne.KeyEnd:
		return d.moveByLine(key)
	case fyne.KeyLeft, fyne.KeyBackspace:
		if e.CursorRow != 0 || e.CursorColumn != 0 || d.from == 0 {
			return false
		}
		if d.gap != "" {
			d.place(len(strings.TrimSuffix(text, "\n")), false)
			return true
		}
		from := d.from
		if d.marker != nil {
			if key == fyne.KeyBackspace {
				switch d.marker.Kind {
				case "heading":
					return d.format("heading")
				case "item":
					return d.format("bullet")
				}
				return d.format("checklist")
			}
			from = d.marker.Start
			if from == 0 {
				return true
			}
		}
		if key == fyne.KeyBackspace {
			return d.joinLine(from - 1)
		}
		d.place(from-1, false)
		return true
	case fyne.KeyRight, fyne.KeyDelete:
		if d.to == len(text) {
			return false
		}
		if d.cursor() != d.to {
			return false
		}
		if key == fyne.KeyDelete {
			return d.joinLine(d.to)
		}
		d.place(d.to+1, false)
		return true
	}
	return false
}

// Navigate the visible text. Hidden delimiters and list prefixes have no
// column, and a large heading can wrap sooner than the native entry.
func (d *document) moveByLine(key fyne.KeyName) bool {
	e := d.ui.body
	if e.shift {
		return false
	}
	up := key == fyne.KeyUp
	column := e.CursorColumn
	if lines := e.styledLines(); len(lines) != 0 {
		offset := e.byteOffset()
		row := 0
		for row+1 < len(lines) && lines[row+1].start <= offset {
			row++
		}
		switch key {
		case fyne.KeyHome:
			e.setCursor(lines[row].start)
			return true
		case fyne.KeyEnd:
			e.setCursor(lines[row].end)
			return true
		}
		column = utf8.RuneCountInString(e.Text[lines[row].start:offset])
		if up && row > 0 {
			e.moveToColumn(lines[row-1], column)
			return true
		}
		if !up && row+1 < len(lines) {
			e.moveToColumn(lines[row+1], column)
			return true
		}
	} else if key == fyne.KeyHome || key == fyne.KeyEnd {
		return false
	} else if up {
		if e.CursorRow > 0 {
			return false
		}
	} else {
		e.CursorRow++
		next := e.CursorTextOffset() - e.CursorColumn
		e.CursorRow--
		if next > 0 {
			return false
		}
	}

	text := d.ui.selected.Text
	if up {
		if d.gap != "" {
			d.place(len(strings.TrimSuffix(text, "\n")), false)
			return true
		}
		from := d.from
		if d.marker != nil {
			from = d.marker.Start
		}
		if from == 0 {
			return false
		}
		d.place(from-1, false)
	} else {
		if d.to == len(text) {
			return false
		}
		d.place(d.to+1, false)
	}
	if lines := e.styledLines(); len(lines) != 0 {
		row := 0
		if up {
			row = len(lines) - 1
		}
		e.moveToColumn(lines[row], column)
	} else {
		if !up {
			e.Entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnd})
		}
		e.CursorColumn = min(column, e.CursorColumn)
		e.Refresh()
	}
	return true
}

func (e *input) moveToColumn(line styledLine, column int) {
	e.setCursor(columnAt(e.Text[:line.end], line.start, column))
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
	blankAt func(float32) int
}

func (w *clickArea) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(w.content) }
func (w *clickArea) Cursor() desktop.Cursor              { return desktop.TextCursor }
func (w *clickArea) Tapped(event *fyne.PointEvent)       { w.click(event.Position) }

// Fyne gives the innermost scroller the entire wheel event. A horizontal
// scroller can even turn a vertical wheel into a sideways scroll. Cover the
// viewport with a wheel-only target so taps and drags still reach the cells.
type pageWheel struct {
	widget.BaseWidget
	page, horizontal *container.Scroll
}

func (d *document) withPageWheel(content fyne.CanvasObject, horizontal *container.Scroll) *fyne.Container {
	wheel := &pageWheel{page: d.scroll, horizontal: horizontal}
	wheel.ExtendBaseWidget(wheel)
	return container.NewStack(content, wheel)
}

func (w *pageWheel) Scrolled(event *fyne.ScrollEvent) {
	if event.Scrolled.DY != 0 {
		vertical := *event
		vertical.Scrolled.DX = 0
		w.page.Scrolled(&vertical)
	}
	if event.Scrolled.DX != 0 && w.horizontal != nil {
		horizontal := *event
		horizontal.Scrolled.DY = 0
		w.horizontal.Scrolled(&horizontal)
	}
}

func (w *pageWheel) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}
