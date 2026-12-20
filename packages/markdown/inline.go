package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gm "github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Rich is one editable fragment. Text and Runs use visible UTF-8 offsets.
// Only paired formatting delimiters are hidden. Keep all other Markdown,
// including escapes, whitespace and link targets, exactly as written.
type Rich struct {
	Text   string
	Runs   []Run
	Prefix int // Source length of a list or ATX heading prefix, still in Text.
	Level  int // ATX heading level, zero otherwise.
	source string
	edges  []edge
}

type edge struct {
	pos  int    // visible offset
	mark string // exact source bytes hidden at pos
	open bool
	span *inlineSpan
}

type inlineSpan struct {
	left, from, to, right int // source ranges [left,from) and [to,right)
	start, end            int // visible range
	action                string
}

// Goldmark records a starting position but not a closing one. Observe its
// delimiter matches so nested, escaped and partially consumed markers follow
// exactly the same GFM rules as the reader. State belongs to each token.
var editorParser = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote),
	goldmark.WithParserOptions(gm.WithInlineParsers(
		util.Prioritized(trackedParser{gm.NewEmphasisParser()}, 50),
		util.Prioritized(trackedParser{extension.NewStrikethroughParser()}, 50),
		util.Prioritized(trackedParser{gm.NewCodeSpanParser()}, 50),
	)),
).Parser()

const editorSpan = "dense-inline"

type trackedParser struct{ gm.InlineParser }

func (p trackedParser) Parse(parent ast.Node, reader text.Reader, ctx gm.Context) ast.Node {
	_, before := reader.Position()
	node := p.InlineParser.Parse(parent, reader, ctx)
	switch n := node.(type) {
	case *gm.Delimiter:
		n.Processor = &trackedMarker{DelimiterProcessor: n.Processor, left: n.Segment.Start, right: n.Segment.Stop}
	case *ast.CodeSpan:
		_, after := reader.Position()
		first, _ := n.FirstChild().(*ast.Text)
		last, _ := n.LastChild().(*ast.Text)
		if first == nil || last == nil {
			return node
		}
		n.SetAttributeString(editorSpan, &inlineSpan{
			left: before.Start, from: first.Segment.Start, to: last.Segment.Stop, right: after.Start, action: "code",
		})
	}
	return node
}

type trackedMarker struct {
	gm.DelimiterProcessor
	left, right int
	closer      *trackedMarker
}

func (m *trackedMarker) CanOpenCloser(open, close *gm.Delimiter) bool {
	m.closer, _ = close.Processor.(*trackedMarker)
	return m.closer != nil && m.DelimiterProcessor.CanOpenCloser(open, close)
}

func (m *trackedMarker) OnMatch(count int) ast.Node {
	node := m.DelimiterProcessor.OnMatch(count)
	action := "strike"
	if emphasis, ok := node.(*ast.Emphasis); ok {
		action = "italic"
		if emphasis.Level == 2 {
			action = "bold"
		}
	}
	node.SetAttributeString(editorSpan, &inlineSpan{
		left: m.right - count, from: m.right, to: m.closer.left, right: m.closer.left + count, action: action,
	})
	m.right -= count
	m.closer.left += count
	return node
}

func Inline(source string) *Rich {
	line, _, _ := strings.Cut(source, "\n")
	prefix, level := 0, 0
	match := linePrefix.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	if lineStyle(match) != "" && !strings.Contains(match[1], ">") && len(match[1]) < 4 &&
		strings.ContainsAny(match[0][len(match[1]):], " \t") {
		prefix, level = len(match[0]), len(match[4])
	}
	plain := func() *Rich {
		r := &Rich{Text: source, source: source, Runs: []Run{}, Prefix: prefix, Level: level}
		if source != "" {
			r.Runs = append(r.Runs, Run{Text: source})
		}
		return r
	}
	if !strings.ContainsAny(source, "*_~`") {
		return plain()
	}
	doc := editorParser.Parse(text.NewReader([]byte(source)))
	r := &Rich{source: source, Runs: []Run{}, Prefix: prefix, Level: level}
	var visible strings.Builder
	var stack []Run
	var style Run
	last := 0
	write := func(end int) {
		if end > last {
			run := style
			run.Start, run.Text = visible.Len(), source[last:end]
			r.Runs = append(r.Runs, run)
			visible.WriteString(run.Text)
		}
	}
	valid := true
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		value, ok := node.AttributeString(editorSpan)
		if !ok {
			return ast.WalkContinue, nil
		}
		s := value.(*inlineSpan)
		a, b := s.left, s.from
		if !entering {
			a, b = s.to, s.right
		}
		if a < last || b <= a || b > len(source) {
			valid = false
			return ast.WalkStop, nil
		}
		write(a)
		r.edges = append(r.edges, edge{visible.Len(), source[a:b], entering, s})
		last = b
		if entering {
			s.start = visible.Len()
			stack = append(stack, style)
			switch s.action {
			case "bold":
				style.Bold = true
			case "italic":
				style.Italic = true
			case "strike":
				style.Strike = true
			case "code":
				style.Code = true
			}
		} else {
			s.end = visible.Len()
			style = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		}
		return ast.WalkContinue, nil
	})
	if !valid || len(r.edges) == 0 {
		return plain()
	}
	write(len(source))
	r.Text = visible.String()
	return r
}

func clampOffset(s string, pos int) int {
	pos = max(0, min(pos, len(s)))
	for pos > 0 && pos < len(s) && !utf8.RuneStart(s[pos]) {
		pos--
	}
	return pos
}

// SourceOffset puts a boundary caret outside both adjacent styled spans.
// Typing after completing **bold** should continue as ordinary text.
func (r *Rich) SourceOffset(pos int) int {
	pos = clampOffset(r.Text, pos)
	out := pos
	for _, e := range r.edges {
		if e.pos > pos || e.pos == pos && e.open {
			break
		}
		out += len(e.mark)
	}
	return out
}

func (r *Rich) VisibleOffset(pos int) int {
	pos = clampOffset(r.source, pos)
	for _, e := range r.edges {
		if e.pos >= pos {
			break
		}
		pos = max(e.pos, pos-len(e.mark))
	}
	return pos
}

// TypeStar handles a single asterisk typed in the formatted editor. Use
// Goldmark's matched span so escapes, list markers and code stay literal.
// Pasted and existing Markdown still use ordinary GFM emphasis rules.
func (r *Rich) TypeStar(value string, caret int) Edit {
	edit := r.Replace(value, caret)
	src, at := edit.Text, edit.Start-1
	if at < 0 || src[at] != '*' || !strings.Contains(r.Text, "*") {
		return edit
	}
	afterCode := 0
	for _, e := range Inline(src).edges {
		s := e.span
		if !e.open && s.action == "code" {
			afterCode = s.right
		}
		if !e.open || e.mark != "*" || s.action != "italic" || (at != s.left && at != s.to) {
			continue
		}
		// A partially typed **bold** or ***both*** can temporarily
		// parse as emphasis. Never double part of a delimiter run.
		if s.left > 0 && src[s.left-1] == '*' || src[s.from] == '*' ||
			src[s.to-1] == '*' || s.right < len(src) && src[s.right] == '*' {
			return edit
		}
		// Until the user closes a code span, Goldmark sees its contents
		// as ordinary prose. Avoid rewriting the example being typed.
		for i := afterCode; i < s.left; i++ {
			if src[i] == '\\' {
				i++
			} else if src[i] == '`' {
				return edit
			}
		}
		out := src[:s.left] + "*" + src[s.left:s.right] + "*" + src[s.right:]
		pos := edit.Start + 1
		if at == s.to {
			pos++
		}
		return Edit{out, pos, pos}
	}
	return edit
}

// Replace reconciles a native field edit with its hidden Markdown markers.
// The caret is in value. The returned text and caret are in Markdown source.
func (r *Rich) Replace(value string, caret int) Edit {
	caret = clampOffset(value, caret)
	if len(r.edges) == 0 {
		return Edit{value, caret, caret}
	}
	if value == r.Text {
		pos := r.SourceOffset(caret)
		return Edit{r.source, pos, pos}
	}
	// Constrain the diff by the new caret so insertion or deletion inside
	// repeated text changes the right occurrence.
	left := 0
	for left < min(caret, len(r.Text)) && r.Text[left] == value[left] {
		left++
	}
	left = clampOffset(value, left)
	right, next := len(r.Text), len(value)
	for right > left && next > caret && r.Text[right-1] == value[next-1] {
		right--
		next--
	}
	for next < len(value) && !utf8.RuneStart(value[next]) {
		right++
		next++
	}

	// Keep any part of a style that survives the edit. A replacement
	// inside a single span inherits its style. One crossing an edge does not.
	edges := make([]edge, 0, len(r.edges))
	var opens []int
	for _, e := range r.edges {
		a, b := e.span.start, e.span.end
		switch {
		case b <= left:
		case a >= right:
			a, b = a+next-right, b+next-right
		case a >= left && b <= right && (a != left || b != right):
			continue
		default:
			if a > left {
				a = next
			}
			if b < right {
				b = left
			} else {
				b += next - right
			}
		}
		if a >= b {
			continue
		}
		if e.open {
			e.pos = a
			opens = append(opens, len(edges))
		} else {
			i := opens[len(opens)-1]
			opens = opens[:len(opens)-1]
			open := &edges[i]
			// Emphasis cannot enclose leading/trailing whitespace. Only
			// trim as far as the first or last nested delimiter. Spaces
			// inside an inline code span must stay inside its backticks.
			if e.span.action != "code" && e.span.start <= right && e.span.end >= left {
				first, last := b, a
				if i+1 < len(edges) {
					first, last = edges[i+1].pos, edges[len(edges)-1].pos
				}
				a = first - len(strings.TrimLeftFunc(value[a:first], unicode.IsSpace))
				b = last + len(strings.TrimRightFunc(value[last:b], unicode.IsSpace))
				if a >= b {
					edges = edges[:i]
					continue
				}
				// GFM does not allow underscores within a word. Keep
				// emphasis when the user types up against an existing span.
				if open.mark[0] == '_' && touchesWord(value, a, b) {
					open.mark = strings.Repeat("*", len(open.mark))
					e.mark = open.mark
				}
			}
			open.pos, e.pos = a, b
		}
		edges = append(edges, e)
	}
	if next == left && right > left {
		edges = r.joinSpans(edges, left)
	}
	var out strings.Builder
	last, cursor := 0, caret
	for _, e := range edges {
		out.WriteString(value[last:e.pos])
		out.WriteString(e.mark)
		if e.pos < caret || e.pos == caret && !e.open {
			cursor += len(e.mark)
		}
		last = e.pos
	}
	out.WriteString(value[last:])
	return Edit{out.String(), cursor, cursor}
}

// Deleting a newline inserted by InlineBreak rejoins matching styles.
// After dropping any fully selected spans, remove matching delimiter pairs
// at the join from outermost to innermost. Leaving both pairs in the source
// would expose markers as literal text, as in **he****llo**.
func (r *Rich) joinSpans(edges []edge, pos int) []edge {
	for i, e := range edges {
		if e.pos != pos || !e.open {
			continue
		}
		a, b := i, i
		restore := make(map[*inlineSpan]bool)
		for a > 0 && b < len(edges) {
			close, open := edges[a-1], edges[b]
			if close.pos != pos || close.open || open.pos != pos || !open.open || close.mark != open.mark {
				break
			}
			// The joined span no longer touches a word at this edge.
			// Preserve underscore syntax when both halves used it.
			if r.source[close.span.to] == '_' && r.source[open.span.left] == '_' {
				restore[close.span], restore[open.span] = true, true
			}
			a--
			b++
		}
		edges = append(edges[:a], edges[b:]...)
		if len(restore) > 0 {
			for i, e := range edges {
				if restore[e.span] {
					edges[i].mark = r.source[e.span.left:e.span.from]
				}
			}
		}
		break
	}
	return edges
}

func touchesWord(value string, start, end int) bool {
	word := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
	}
	before, _ := utf8.DecodeLastRuneInString(value[:start])
	after, _ := utf8.DecodeRuneInString(value[end:])
	return word(before) || word(after)
}

// Format takes a visible selection and returns the corresponding source edit.
func (r *Rich) Format(start, end int, action string) Edit {
	if start > end {
		start, end = end, start
	}
	for _, e := range r.edges {
		s := e.span
		if e.open && s.start == start && s.end == end && s.action == action {
			src := r.source
			return Edit{src[:s.left] + src[s.from:s.to] + src[s.right:], s.left, s.left + s.to - s.from}
		}
	}
	return Format(r.source, r.SourceOffset(start), r.SourceOffset(end), action)
}
