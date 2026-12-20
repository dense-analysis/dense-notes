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

// Format applies a toolbar action or continues a list on Enter. An unchanged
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
	case "enter":
		return e.continueList()
	case "checklist", "bullet", "heading":
		return e.formatLines(action)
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
				item := listItem(e.Text[:from+len(line)], from+len(prefix))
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

// Check the parser's actual list markers, including empty items without
// visible runs. A lookalike in a code block or thematic break won't match.
func listItem(source string, marker int) ast.Node {
	doc := parser.Parse(text.NewReader([]byte(source)))
	var item ast.Node
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && node.Kind() == ast.KindListItem && node.Pos() == marker {
			item = node
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return item
}

// A blank separator keeps a new paragraph from becoming a lazy continuation
// of the preceding item. Preserve surrounding quotes.
func separator(source string, item ast.Node, indent string) string {
	if item == nil || item.HasBlankPreviousLines() {
		return ""
	}
	list := item.Parent()
	prev := list.PreviousSibling()
	if item.PreviousSibling() != nil || list.Parent().Kind() == ast.KindListItem || prev != nil && prev.Kind() == ast.KindList {
		return strings.TrimRight(indent, " \t") + newline(source)
	}
	return ""
}

func (e Edit) continueList() Edit {
	from := strings.LastIndexByte(e.Text[:e.Start], '\n') + 1
	to := len(e.Text)
	if n := strings.IndexByte(e.Text[e.Start:], '\n'); n >= 0 {
		to = e.Start + n
	}
	line := strings.TrimSuffix(e.Text[from:to], "\r")
	match := linePrefix.FindStringSubmatch(line)
	if match[2] == "" || e.Start < from+len(match[0]) || e.End > from+len(line) {
		return e
	}
	item := listItem(e.Text[:to], from+len(match[1]))
	if item == nil {
		return e
	}

	if strings.TrimSpace(line[len(match[0]):]) == "" {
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
	if match[3] != "" {
		insert += "[ ] "
	}
	pos := e.Start + len(insert)
	return Edit{e.Text[:e.Start] + insert + e.Text[e.End:], pos, pos}
}
