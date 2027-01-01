package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Edit keeps the selection with the text it belongs to. Like Block, its
// offsets count UTF-8 bytes. Equal offsets indicate a collapsed caret.
type Edit struct {
	Text       string
	Start, End int
}

// Format applies a toolbar action or handles a structural edit. An unchanged
// Text for Enter means the client should insert its ordinary newline.
func Format(source string, start, end int, action string) Edit {
	if start > end {
		start, end = end, start
	}
	if start < 0 || end > len(source) ||
		start < len(source) && !utf8.RuneStart(source[start]) ||
		end < len(source) && !utf8.RuneStart(source[end]) {
		return Edit{Text: source}
	}
	e := Edit{source, start, end}
	switch action {
	case "enter", "sourceEnter":
		return e.enter(action == "enter")
	case "backspace":
		return e.backspace()
	case "checklist", "bullet", "heading":
		return e.formatLines(action)
	case "indent", "outdent", "checkAll", "uncheckAll", "clearChecked":
		return e.formatList(action)
	case "bold":
		return e.inline("**")
	case "italic":
		return e.inline("*")
	case "strike":
		return e.inline("~~")
	case "code":
		return e.inline("`")
	case "mermaid":
		nl := newline(e.Text)
		return e.insertBlock("```mermaid"+nl+"flowchart LR"+nl+"    A[Plan] --> B[Do] --> C[Review]"+nl+"```", 0)
	case "table":
		return e.insertTable()
	default:
		return e
	}
}

// Backspace at the start of a formatted field can reach a hidden list
// marker or the line break just outside that field. Ordinary character
// and selection deletion belong to the native editor.
func (e Edit) backspace() Edit {
	if e.Start != e.End || e.Start == 0 {
		return e
	}
	if e.Text[e.Start-1] == '\n' {
		return JoinLine(e.Text, e.Start-1)
	}
	from := strings.LastIndexByte(e.Text[:e.Start], '\n') + 1
	prefix := e.Text[from:e.Start]
	// A blank line between blocks can still have indentation in the
	// source. The empty field has no characters for Android to delete.
	if strings.Trim(prefix, " \t") == "" {
		at := e.Start - 1
		return Edit{e.Text[:at] + e.Text[e.Start:], at, at}
	}
	match := linePrefix.FindStringSubmatch(prefix)
	if match[2] == "" || from+len(match[0]) != e.Start {
		return e
	}
	item := blockMarker(e.Text, from+len(match[1]), ast.KindListItem)
	if item == nil {
		return e
	}
	// An empty task has no label to turn into a paragraph. Remove its
	// whole row, unless the label continues on the next line.
	if match[3] != "" && item.FirstChild() != nil && item.FirstChild().Lines().Len() == 1 {
		rest, after, more := strings.Cut(e.Text[e.Start:], "\n")
		if strings.Trim(rest, " \t\r") == "" {
			before := e.Text[:from]
			caret := len(strings.TrimSuffix(strings.TrimSuffix(before, "\n"), "\r"))
			if !more {
				before = before[:caret]
			}
			return Edit{before + after, caret, caret}
		}
	}
	return e.formatLines(lineStyle(match))
}

// JoinLine removes one line ending at a block boundary. Delete approaches
// CRLF from its left, Backspace from its right.
func JoinLine(text string, at int) Edit {
	if at >= 0 && at < len(text) && text[at] == '\r' {
		at++
	}
	if at < 0 || at >= len(text) || text[at] != '\n' {
		return Edit{Text: text}
	}
	end := at + 1
	if at > 0 && text[at-1] == '\r' {
		at--
	}
	// Join matching spans when Enter split styled text across blocks.
	if at > 0 && end < len(text) && text[at-1] == text[end] && strings.ContainsRune("*_`~", rune(text[end])) {
		rich := Inline(text)
		left, right := rich.VisibleOffset(at), rich.VisibleOffset(end)
		return rich.Replace(rich.Text[:left]+rich.Text[right:], left)
	}
	return Edit{text[:at] + text[end:], at, at}
}

func (e Edit) inline(marker string) Edit {
	// Keep surrounding spaces outside the delimiters for valid emphasis.
	if selected := strings.Trim(e.Text[e.Start:e.End], " \t\r\n"); selected != "" {
		e.Start += strings.Index(e.Text[e.Start:e.End], selected)
		e.End = e.Start + len(selected)
	}
	left, body, right := e.Text[:e.Start], e.Text[e.Start:e.End], e.Text[e.End:]
	open, close := marker, marker
	if marker == "`" && strings.Contains(body, "`") {
		// A code span needs a longer fence than any literal run of ticks.
		longest, run := 0, 0
		for _, r := range body {
			if r == '`' {
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
		}
		open = strings.Repeat("`", longest+1)
		close = open
		if strings.HasPrefix(body, "`") || strings.HasSuffix(body, "`") {
			open, close = open+" ", " "+close
		}
	}
	marked := func(before, after string) bool {
		if !strings.HasSuffix(before, open) || !strings.HasPrefix(after, close) {
			return false
		}
		// Don't strip one star from a bold selection when adding italics.
		return marker != "*" || !strings.HasSuffix(before, "**") || strings.HasSuffix(before, "***")
	}
	switch {
	case marked(left, right):
		return Edit{left[:len(left)-len(open)] + body + right[len(close):], e.Start - len(open), e.End - len(open)}
	case len(body) >= len(open)+len(close) && marked(body, body):
		body = body[len(open) : len(body)-len(close)]
		return Edit{left + body + right, e.Start, e.Start + len(body)}
	default:
		return Edit{left + open + body + close + right, e.Start + len(open), e.End + len(open)}
	}
}

// Preserve indentation and quote nesting separately from the list marker.
// Groups are indentation, bullet or number, optional checkbox, and heading.
var linePrefix = regexp.MustCompile(`^((?:[ \t]*>[ \t]?)*[ \t]*)(?:([-*+]|[0-9]{1,9}[.)])(?:[ \t]+|$)(\[[ xX\t]\][ \t]*)?|(#{1,6})(?:[ \t]+|$))?`)

func lineStyle(match []string) string {
	switch {
	case match[4] != "":
		return "heading"
	case match[3] != "":
		return "checklist"
	case match[2] != "":
		return "bullet"
	}
	return ""
}

// RetypeHeading consumes one to six leading hashes and the typed space
// immediately before caret in an existing ATX heading's title. A zero caret
// signals an ordinary edit. The original separator and title markup survive.
func RetypeHeading(source string, caret int) Edit {
	line, _, _ := strings.Cut(source, "\n")
	match := linePrefix.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	prefix, indent, marker := match[0], match[1], match[4]
	level := caret - len(prefix) - 1
	if marker == "" || len(indent) > 3 || strings.Trim(indent, " ") != "" ||
		level < 1 || level > 6 || caret > len(line) || line[caret-1] != ' ' ||
		strings.Trim(line[len(prefix):caret-1], "#") != "" {
		return Edit{Text: source}
	}
	sep := prefix[len(indent)+len(marker):]
	prefix = indent + line[len(prefix):caret-1] + sep
	return Edit{prefix + source[caret:], len(prefix), len(prefix)}
}

func (e Edit) formatLines(action string) Edit {
	from := strings.LastIndexByte(e.Text[:e.Start], '\n') + 1
	to := e.End
	if e.Start < to && e.Text[to-1] == '\n' {
		to--
	} else if n := strings.IndexByte(e.Text[to:], '\n'); n >= 0 {
		to += n
	} else {
		to = len(e.Text)
	}
	lines := strings.Split(e.Text[from:to], "\n")
	clear := true
	for _, line := range lines {
		if strings.TrimSpace(line) != "" && lineStyle(linePrefix.FindStringSubmatch(strings.TrimSuffix(line, "\r"))) != action {
			clear = false
			break
		}
	}
	// Apply one action to the entire selection. In a mixed selection,
	// existing items of the requested type retain their checkbox state.
	pos := from
	for i, line := range lines {
		if len(lines) > 1 && strings.TrimSpace(line) == "" {
			pos += len(line) + 1
			continue
		}
		match := linePrefix.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		prefix := match[1]
		if clear && strings.TrimSpace(line) != "" {
			if i == 0 && from > 0 && match[2] != "" {
				item := blockMarker(e.Text[:from+len(line)], from+len(prefix), ast.KindListItem)
				prefix = separator(e.Text, item, prefix) + prefix
			}
		} else {
			switch {
			case lineStyle(match) == action:
				prefix = match[0]
			case action == "heading":
				prefix += "## "
			case action == "bullet":
				prefix += "- "
			case action == "checklist":
				prefix += "- [ ] "
			}
		}
		old := len(match[0])
		shift := func(offset int) int {
			if offset < pos {
				return offset
			}
			return pos + len(prefix) + max(0, offset-pos-old)
		}
		e.Start, e.End = shift(e.Start), shift(e.End)
		lines[i] = prefix + line[old:]
		pos += len(lines[i]) + 1
	}
	e.Text = e.Text[:from] + strings.Join(lines, "\n") + e.Text[to:]
	return e
}

func newline(source string) string {
	if i := strings.IndexByte(source, '\n'); i > 0 && source[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

// Check the parser's actual block markers, including empty items without
// visible runs. A lookalike in a code block or thematic break won't match.
func blockMarker(source string, marker int, kind ast.NodeKind) ast.Node {
	doc := parser.Parse(text.NewReader([]byte(source)))
	var item ast.Node
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && node.Kind() == kind && node.Pos() == marker {
			item = node
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return item
}

// A change of marker starts a new Markdown list, even if the previous
// row is part of the same visible sequence.
func followsListItem(item ast.Node) bool {
	prev := item.Parent().PreviousSibling()
	return item.PreviousSibling() != nil ||
		prev != nil && prev.Kind() == ast.KindList && !item.HasBlankPreviousLines()
}

// A blank separator keeps a new paragraph from becoming a lazy continuation
// of the preceding item. Preserve surrounding quotes.
func separator(source string, item ast.Node, indent string) string {
	if item == nil || item.HasBlankPreviousLines() {
		return ""
	}
	if followsListItem(item) || item.Parent().Parent().Kind() == ast.KindListItem {
		return strings.TrimRight(indent, " \t") + newline(source)
	}
	return ""
}

func (e Edit) enter(formatted bool) Edit {
	from := strings.LastIndexByte(e.Text[:e.Start], '\n') + 1
	to := len(e.Text)
	if n := strings.IndexByte(e.Text[e.Start:], '\n'); n >= 0 {
		to = e.Start + n
	}
	line := strings.TrimSuffix(e.Text[from:to], "\r")
	match := linePrefix.FindStringSubmatch(line)
	start, end := from+len(match[0]), from+len(line)
	if e.Start == end && e.End == end {
		info := line[len(match[0]):]
		if strings.HasPrefix(info, "```") || strings.HasPrefix(info, "~~~") {
			if fence, ok := blockMarker(e.Text, start, ast.KindFencedCodeBlock).(*ast.FencedCodeBlock); ok {
				// Continue a quote or list without repeating its bullet.
				indent := match[1] + strings.Repeat(" ", len(match[0])-len(match[1]))
				return e.openFence(fence, info, indent)
			}
		}
	}
	if match[2] == "" && match[4] == "" || e.Start < start || e.End > end {
		return e
	}
	marker := from + len(match[1])
	if match[4] != "" {
		if blockMarker(e.Text[:to], marker, ast.KindHeading) == nil {
			return e
		}
		return e.splitLine(start, end, newline(e.Text))
	}
	item := blockMarker(e.Text[:end], marker, ast.KindListItem)
	if item == nil {
		return e
	}

	// In the formatted view the first marker starts a list, even if the
	// user hasn't typed a label yet. A subsequent empty item exits it.
	if strings.TrimSpace(line[len(match[0]):]) == "" && (!formatted || followsListItem(item)) {
		before := e.Text[:from] + separator(e.Text, item, match[1]) + match[1]
		return Edit{before + e.Text[from+len(line):], len(before), len(before)}
	}
	bullet := match[2]
	if len(bullet) > 1 {
		n, _ := strconv.Atoi(bullet[:len(bullet)-1])
		if n < 999999999 {
			bullet = strconv.Itoa(n+1) + bullet[len(bullet)-1:]
		}
	}
	insert := newline(e.Text) + match[1] + bullet + " "
	if insert[0] == '\r' && marker+len(match[2]) == end {
		// Goldmark needs a space between a bare list marker and CRLF.
		insert = " " + insert
	}
	if match[3] != "" {
		insert += "[ ] "
	}
	return e.splitLine(start, end, insert)
}

func (e Edit) openFence(fence *ast.FencedCodeBlock, info, indent string) Edit {
	data := []byte(e.Text)
	_, end := blockRange(data, fence)
	insert := newline(e.Text) + indent
	caret := e.Start + len(insert)
	// The parser may have used a later example's closing line for this
	// opener. Reuse a closing line only if the following complete blocks
	// would still be intact without the opener.
	closed := hasClosingFence(data, fence, end)
	if closed && strings.Count(e.Text[e.Start:], info[:3]) > 1 {
		rest := data[e.Start:]
		doc := parser.Parse(text.NewReader(rest))
		closed = countFences(doc, rest, 0) <= countFences(fence.OwnerDocument(), data, end)
	}
	if !closed {
		length := 3
		for length < len(info) && info[length] == info[0] {
			length++
		}
		insert += insert + info[:length]
	}
	return Edit{e.Text[:e.Start] + insert + e.Text[e.End:], caret, caret}
}

func countFences(doc ast.Node, data []byte, from int) int {
	count := 0
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := node.(*ast.FencedCodeBlock); entering && ok && f.Pos() >= from {
			if _, end := blockRange(data, f); hasClosingFence(data, f, end) {
				count++
			}
		}
		return ast.WalkContinue, nil
	})
	return count
}

// InlineBreak inserts a line break at source offsets in the active text.
// Both fragments must still render independently if Enter is pressed again
// and the two lines become separate paragraphs.
func InlineBreak(source string, start, end int) Edit {
	start, end = clampOffset(source, min(start, end)), clampOffset(source, max(start, end))
	return Edit{source, start, end}.splitLine(0, len(source), newline(source))
}

// A style split by Enter needs a closing delimiter on the old line
// and a fresh opening delimiter on the new one.
func (e Edit) splitLine(start, end int, insert string) Edit {
	if e.Start != e.End || e.Start > start && e.End < end {
		label := Inline(e.Text[start:end])
		if len(label.edges) > 0 {
			left, right := label.VisibleOffset(e.Start-start), label.VisibleOffset(e.End-start)
			before := e.Text[:start] + label.Replace(label.Text[:left], left).Text + insert
			after := label.Replace(label.Text[right:], 0).Text + e.Text[end:]
			return Edit{before + after, len(before), len(before)}
		}
	}
	pos := e.Start + len(insert)
	return Edit{e.Text[:e.Start] + insert + e.Text[e.End:], pos, pos}
}
