package markdown

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	gfm "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// ListAt reports the list toolbar to show at a Markdown byte offset.
func ListAt(source string, offset int) string {
	item := listItemAt(source, offset)
	switch {
	case item == nil:
		return ""
	case taskOf(item) != nil:
		return "checklist"
	case item.Parent().(*ast.List).IsOrdered():
		return "numbered"
	default:
		return "bullet"
	}
}

func taskOf(item *ast.ListItem) *gfm.TaskCheckBox {
	if first := item.FirstChild(); first != nil {
		task, _ := first.FirstChild().(*gfm.TaskCheckBox)
		return task
	}
	return nil
}

// Use the parser's markers, including empty items with no rendered runs.
// A marker in a code sample or table isn't a list item.
func listItemAt(source string, offset int) *ast.ListItem {
	if offset < 0 || offset > len(source) || !strings.ContainsAny(source, "-*+.)") {
		return nil
	}
	start := strings.LastIndexByte(source[:offset], '\n') + 1
	data := []byte(source)
	end := lineEnd(data, offset)
	var found *ast.ListItem
	doc := parser.Parse(text.NewReader(data))
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || node.Type() == ast.TypeInline {
			return ast.WalkSkipChildren, nil
		}
		switch n := node.(type) {
		case *ast.ListItem:
			if n.Pos() >= start && n.Pos() <= end {
				found = n
			}
		case *ast.TextBlock, *ast.Paragraph:
			if item, ok := n.Parent().(*ast.ListItem); ok {
				from, to := blockRange(data, n)
				if start >= from && start <= to {
					found = item
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return found
}

// Make one pass over disjoint source changes. Offsets inside deleted text
// collapse to the deletion point. Other offsets follow their original text.
type listEdit struct {
	Edit
	data         []byte
	out          strings.Builder
	next, quotes int
}

func (e *listEdit) replace(start, end int, replacement string) {
	e.out.Write(e.data[e.next:start])
	at := e.out.Len()
	e.out.WriteString(replacement)
	shift := func(p int) int {
		if p < at {
			return p
		}
		return e.out.Len() + max(0, p-at-(end-start))
	}
	e.Start, e.End = shift(e.Start), shift(e.End)
	e.next = end
}

func (e Edit) formatList(action string) Edit {
	item := listItemAt(e.Text, e.Start)
	if item == nil {
		return e
	}
	start := strings.LastIndexByte(e.Text[:item.Pos()], '\n') + 1
	b := listEdit{Edit: e, data: []byte(e.Text), quotes: strings.Count(e.Text[start:item.Pos()], ">")}
	if action == "indent" || action == "outdent" {
		b.move(item, e.End, action == "indent")
	} else {
		b.editChecklist(item, action)
		if action != "clearChecked" {
			// Checkbox marks occupy one byte, so even a selection inside
			// the marker keeps its original offsets.
			e.Text = string(b.data)
			return e
		}
	}
	if b.next == 0 {
		return e
	}
	b.out.Write(b.data[b.next:])
	b.Text = b.out.String()
	if action == "clearChecked" && b.next == len(e.Text) && !strings.HasSuffix(e.Text, "\n") {
		// A removed final row with no newline owns the preceding line break.
		b.Text = strings.TrimSuffix(strings.TrimSuffix(b.Text, "\n"), "\r")
		b.Start, b.End = min(b.Start, len(b.Text)), min(b.End, len(b.Text))
	}
	return b.Edit
}

func (e *listEdit) lineStart(item *ast.ListItem) int {
	return bytes.LastIndexByte(e.data[:item.Pos()], '\n') + 1
}

func (e *listEdit) nextLine(pos int) int {
	if n := bytes.IndexByte(e.data[pos:], '\n'); n >= 0 {
		return pos + n + 1
	}
	return len(e.data)
}

// Extend the item over its continuation blocks and any sublists, including
// the closing line of a fence or the last row of a table.
func (e *listEdit) after(item *ast.ListItem) int {
	var n ast.Node = item
	for n.LastChild() != nil && n.LastChild().Type() == ast.TypeBlock && n.Kind() != gfm.KindTable {
		n = n.LastChild()
	}
	_, end := blockRange(e.data, n)
	return e.nextLine(end)
}

// Leave outer blockquote markers in place. Tabs count in columns, even
// when removing one level only consumes part of a tab.
func (e *listEdit) margin(start int) (int, int, int) {
	at := start
	for range e.quotes {
		_, n := util.IndentWidth(e.data[at:], 0)
		if at+n >= len(e.data) || e.data[at+n] != '>' {
			break
		}
		at += n + 1
		if at < len(e.data) && (e.data[at] == ' ' || e.data[at] == '\t') {
			at++
		}
	}
	width, n := util.IndentWidth(e.data[at:], 0)
	return at, at + n, width
}

func (e *listEdit) shift(from, until, by int) {
	if by == 0 {
		return
	}
	for i := from; i < until; i = e.nextLine(i) {
		at, content, width := e.margin(i)
		if content < len(e.data) && e.data[content] != '\r' && e.data[content] != '\n' {
			e.replace(at, content, strings.Repeat(" ", max(0, width+by)))
		}
	}
}

func parentItem(item *ast.ListItem) *ast.ListItem {
	parent, _ := item.Parent().Parent().(*ast.ListItem)
	return parent
}

// Each offset includes the bullet or ordered number and its following
// spacing, relative to the content column of the enclosing item.
func contentIndent(item *ast.ListItem) int {
	column := 0
	for p := item; p != nil; p = parentItem(p) {
		column += p.Offset
	}
	return column
}

func (e *listEdit) move(first *ast.ListItem, end int, indent bool) {
	list := first.Parent().(*ast.List)
	target, number := 0, 1
	var blank bool
	if indent {
		prev, _ := first.PreviousSibling().(*ast.ListItem)
		if prev == nil {
			// A change of bullet character or list type starts a new list.
			if l, ok := list.PreviousSibling().(*ast.List); ok && !first.HasBlankPreviousLines() {
				prev, _ = l.LastChild().(*ast.ListItem)
			}
		}
		if prev == nil {
			return
		}
		target = contentIndent(prev)
		// GFM requires a new numbered sublist interrupting a paragraph
		// to start at 1. Empty markers require a blank separator as well.
		if l, ok := prev.LastChild().(*ast.List); ok && l.Marker == list.Marker {
			number = l.Start + l.ChildCount()
		} else if first.FirstChild() == nil && !first.HasBlankPreviousLines() {
			blank = true
		}
	} else if parent := parentItem(first); parent != nil {
		_, _, target = e.margin(e.lineStart(parent))
		if l := parent.Parent().(*ast.List); l.Marker == list.Marker {
			number = l.Start + 1
			for n := parent.PreviousSibling(); n != nil; n = n.PreviousSibling() {
				number++
			}
		}
	}
	for n := ast.Node(first); n != nil; n = n.NextSibling() {
		item := n.(*ast.ListItem)
		start := e.lineStart(item)
		if item != first && start >= end {
			break
		}
		at, marker, width := e.margin(start)
		if marker != item.Pos() || target == width {
			continue
		}
		prefix := strings.Repeat(" ", target)
		if blank && item == first {
			prefix = newline(e.Text) + e.Text[start:at] + prefix
		}
		by := target - width
		if list.IsOrdered() {
			digits := strconv.Itoa(min(number, 999999999))
			count := bytes.IndexByte(e.data[marker:], list.Marker)
			prefix += digits
			marker += count
			by += len(digits) - count
			number++
		}
		e.replace(at, marker, prefix)
		e.shift(e.nextLine(start), e.after(item), by)
	}
}

// A blank line separates checklists, even when the Markdown parser groups
// them into a single loose list. The boundary can fall inside a sublist.
func (e *listEdit) checklistRange(pos int) (int, int) {
	from := 0
	for i := 0; i < len(e.data); {
		next := e.nextLine(i)
		if strings.Trim(e.Text[i:next], " \t\r\n>") == "" {
			if i > pos {
				return from, i
			}
			from = next
		}
		i = next
	}
	return from, len(e.data)
}

func (e *listEdit) editChecklist(item *ast.ListItem, action string) {
	if taskOf(item) == nil {
		return
	}
	from, until := e.checklistRange(item.Pos())
	for {
		parent := parentItem(item)
		if parent == nil || taskOf(parent) == nil {
			break
		}
		item = parent
	}
	for {
		prev, _ := item.PreviousSibling().(*ast.ListItem)
		if prev == nil || prev.Pos() < from || taskOf(prev) == nil {
			break
		}
		item = prev
	}
	for n := ast.Node(item); n != nil && n.Pos() < until; n = n.NextSibling() {
		row := n.(*ast.ListItem)
		if taskOf(row) == nil {
			break
		}
		e.editItem(row, from, until, 0, action)
	}
}

func (e *listEdit) editItem(row *ast.ListItem, from, until, promote int, action string) {
	start := e.lineStart(row)
	_, marker, width := e.margin(start)
	clear := false
	if task := taskOf(row); task != nil && marker == row.Pos() && start >= from && start < until {
		switch {
		case action == "checkAll" && !task.IsChecked:
			e.data[task.Pos()+1] = 'x'
		case action == "uncheckAll" && task.IsChecked:
			e.data[task.Pos()+1] = ' '
		case action == "clearChecked":
			clear = task.IsChecked
		}
	}
	cursor, shift := start, promote
	if clear {
		// Remove explicit continuations of the task's first paragraph.
		// Keep unindented text that Markdown treats as a lazy continuation.
		column := contentIndent(row)
		_, end := blockRange(e.data, row.FirstChild())
		cursor = e.nextLine(start)
		for cursor < end {
			if _, _, indent := e.margin(cursor); indent < column {
				break
			}
			cursor = e.nextLine(cursor)
		}
		e.replace(start, cursor, "")
		shift += column - width
	}
	for block := row.FirstChild(); block != nil; block = block.NextSibling() {
		if block.Kind() != ast.KindList {
			continue
		}
		for n := block.FirstChild(); n != nil; n = n.NextSibling() {
			child := n.(*ast.ListItem)
			at := e.lineStart(child)
			if at <= start {
				continue
			}
			e.shift(cursor, at, -shift)
			// Even a child indented more than the minimum must end up
			// level with its removed parent, not under the preceding item.
			amount := promote
			if clear {
				_, _, indent := e.margin(at)
				amount += indent - width
			}
			e.editItem(child, from, until, amount, action)
			cursor = e.after(child)
		}
	}
	e.shift(cursor, e.after(row), -shift)
}
