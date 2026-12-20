package markdown

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/util"
	"golang.org/x/net/html"
)

// Autolinks, fenced examples and comparisons in plain Markdown are not HTML.
var fragment = regexp.MustCompile(`(?i)^<(?:!doctype html|html|body|head|style|script|meta|section|article|div|p|br|hr|h[1-6]|span|font|b|strong|i|em|s|del|strike|a|img|table|ul|ol|li|input|label|pre|code|blockquote)(?:\s|/?>)`)

// Paste converts the rich clipboard flavor, or an explicit HTML fragment when
// the source only supplied text. Plain Markdown passes through unchanged.
func Paste(plain, rich string) string {
	if strings.TrimSpace(rich) == "" || plain == rich {
		if !fragment.MatchString(strings.TrimSpace(plain)) {
			return plain
		}
		rich, plain = plain, ""
	}
	// CF_HTML can include byte offsets and other clipboard metadata.
	if _, body, ok := strings.Cut(rich, "<!--StartFragment-->"); ok {
		rich, _, _ = strings.Cut(body, "<!--EndFragment-->")
	}
	doc, err := html.Parse(strings.NewReader(rich))
	if err != nil {
		return plain
	}
	clean(doc)
	// Text editors sometimes attach a styled HTML copy of Markdown source.
	// Avoid escaping the original headings, task markers or emphasis.
	if plain != "" {
		if text, onlyText := content(doc); onlyText && text == strings.TrimSpace(plain) {
			return plain
		}
	}
	if out := pasteChildren(doc); out != "" {
		return out
	}
	return plain
}

// content also reports whether HTML contains only text and visual wrappers.
func content(doc *html.Node) (string, bool) {
	onlyText := true
	var text strings.Builder
	for node := range doc.Descendants() {
		switch node.Type {
		case html.TextNode:
			text.WriteString(node.Data)
		case html.ElementNode:
			switch node.Data {
			case "html", "body", "span", "font":
			case "p", "div", "br":
				text.WriteByte('\n')
			default:
				onlyText = false
				if node.Data == "li" || node.Data == "tr" {
					text.WriteByte('\n')
				}
			}
		}
	}
	return strings.TrimSpace(text.String()), onlyText
}

// Discard non-content subtrees before reading any text, including inside
// code blocks. The renderer only reads structural attributes explicitly.
func clean(node *html.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == html.ElementNode {
			switch child.Data {
			case "head", "script", "style", "template", "iframe", "object", "noscript", "svg", "textarea":
				node.RemoveChild(child)
			default:
				clean(child)
			}
		}
		child = next
	}
}

func htmlText(source string) string {
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return ""
	}
	clean(doc)
	text, _ := content(doc)
	return text
}

// Defer spaces and style boundaries until the next visible word. This places
// whitespace outside emphasis, joins adjacent identical spans, and closes
// inline formatting at line breaks.
type pasteWriter struct {
	bytes.Buffer
	gap         string
	marks, open []string
	inlineCode  strings.Builder
	cell        bool
}

func pasteChildren(n *html.Node, marks ...string) string {
	w := pasteWriter{marks: marks, cell: n.Data == "td" || n.Data == "th"}
	w.children(n)
	return w.finish()
}

func (w *pasteWriter) finish() string {
	w.gap = ""
	w.marks = nil
	w.emit("") // close any remaining markers
	return w.String()
}

func (w *pasteWriter) emit(s string) {
	w.prefix(s)
	// Match the emitted text, since an HTML wrapper or a comment can
	// separate the exclamation mark and the anchor in the original tree.
	if strings.HasPrefix(s, "[") && bytes.HasSuffix(w.Bytes(), []byte("!")) {
		w.Truncate(w.Len() - 1)
		w.WriteString("\\!")
	}
	w.WriteString(s)
}

func (w *pasteWriter) prefix(s string) {
	if w.inlineCode.Len() > 0 {
		w.WriteString(codeSpan(w.inlineCode.String()))
		w.inlineCode.Reset()
	}
	common := 0
	if !strings.HasSuffix(w.gap, "\n") {
		for common < min(len(w.marks), len(w.open)) && w.marks[common] == w.open[common] {
			common++
		}
	}
	// A delimiter between punctuation and a word can only face the word.
	// Separate it when it must face punctuation, e.g. a bold code span.
	if w.gap == "" && w.Len() != 0 && s != "" && (common < len(w.open) || common < len(w.marks)) {
		before, _ := utf8.DecodeLastRune(w.Bytes())
		after, _ := utf8.DecodeRuneInString(s)
		if util.IsPunctRune(before) && !util.IsPunctRune(after) && common < len(w.open) ||
			!util.IsPunctRune(before) && util.IsPunctRune(after) && common < len(w.marks) {
			w.gap = " "
		}
	}
	for i := len(w.open) - 1; i >= common; i-- {
		w.WriteString(w.open[i])
	}
	if w.Len() > 0 {
		w.WriteString(w.gap)
	}
	for _, mark := range w.marks[common:] {
		w.WriteString(mark)
	}
	w.open = append(w.open[:common], w.marks[common:]...)
	w.gap = ""
}

func (w *pasteWriter) styled(n *html.Node, mark string) {
	if slices.Contains(w.marks, mark) {
		w.children(n)
		return
	}
	w.marks = append(w.marks, mark)
	w.children(n)
	w.marks = w.marks[:len(w.marks)-1]
}

var pasteLiteral = strings.NewReplacer(
	"\\", "\\\\", "*", "\\*", "_", "\\_", "~", "\\~", "`", "\\`",
	"[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "&", "&amp;",
)

func (w *pasteWriter) text(n *html.Node) {
	s := n.Data
	const spaces = " \r\n\t\f"
	for len(s) > 0 {
		if strings.ContainsAny(s[:1], spaces) {
			if w.gap == "" {
				w.gap = " "
			}
			s = strings.TrimLeft(s, spaces)
			continue
		}
		i := strings.IndexAny(s, spaces)
		if i == -1 {
			i = len(s)
		}
		word := pasteLiteral.Replace(s[:i])
		// Escape block syntax only where it can start a block.
		if w.Len() == 0 && w.inlineCode.Len() == 0 || strings.HasSuffix(w.gap, "\n") {
			digits := len(word) - len(strings.TrimLeft(word, "0123456789"))
			if strings.ContainsAny(word[:1], "#=+-|:") {
				word = "\\" + word
			} else if digits > 0 && digits < len(word) && (word[digits] == '.' || word[digits] == ')') {
				word = word[:digits] + "\\" + word[digits:]
			}
		}
		w.emit(word)
		s = s[i:]
	}
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val
		}
	}
	return ""
}

func (w *pasteWriter) children(n *html.Node) {
	for child := range n.ChildNodes() {
		w.node(child)
	}
}

func (w *pasteWriter) node(n *html.Node) {
	if n.Type == html.TextNode {
		w.text(n)
	}
	if n.Type != html.ElementNode {
		return
	}
	switch n.Data {
	case "br":
		if strings.HasSuffix(w.gap, "\n") {
			w.gap = "\n\n"
		} else {
			w.gap = "  \n"
		}
	case "code", "kbd", "samp", "tt", "var", "pre":
		w.code(n)
	case "strong", "b":
		w.styled(n, "**")
	case "i", "em":
		w.styled(n, "*")
	case "s", "strike", "del":
		w.styled(n, "~~")
	case "a", "img":
		w.link(n)
	case "input":
		if strings.EqualFold(attribute(n, "type"), "checkbox") {
			w.checkbox(n)
		}
	case "h1", "h2", "h3", "h4", "h5", "h6", "hr", "blockquote", "ul", "ol", "table":
		w.block(n)
	case "address", "article", "aside", "details", "dialog", "div", "dl", "dt", "dd",
		"fieldset", "figcaption", "figure", "footer", "form", "header", "hgroup", "li",
		"main", "nav", "p", "section", "summary", "tr", "td", "th":
		// Some editors put a task's checkbox before its label paragraph.
		if !(w.gap == " " && (bytes.HasSuffix(w.Bytes(), []byte("[x]")) || bytes.HasSuffix(w.Bytes(), []byte("[ ]")))) {
			w.gap = "\n\n"
		}
		w.children(n)
		w.gap = "\n\n"
	default:
		w.children(n)
	}
}

var pasteURL = strings.NewReplacer("(", "%28", ")", "%29", "<", "%3C", ">", "%3E",
	" ", "%20", "\\", "%5C", "|", "%7C", "\"", "%22")

func (w *pasteWriter) link(n *html.Node) {
	var label, dest, prefix string
	if n.Data == "img" {
		dest = link(attribute(n, "src"))
		if dest == "" {
			return
		}
		label = pasteLiteral.Replace(strings.Join(strings.Fields(attribute(n, "alt")), " "))
		prefix = "!"
	} else {
		dest = link(attribute(n, "href"))
		if dest == "" {
			w.children(n)
			return
		}
		label = pasteChildren(n)
		if heading, title, ok := strings.Cut(label, " "); ok && strings.Trim(heading, "#") == "" && !strings.Contains(title, "\n") {
			prefix, label = heading+" ", title
		}
		label = strings.ReplaceAll(label, "\n\n", "<br><br>")
	}
	w.emit(prefix + "[" + label + "](" + pasteURL.Replace(dest) + ")")
}

func (w *pasteWriter) checkbox(n *html.Node) {
	prefix := "- "
	for parent := range n.Ancestors() {
		if parent.Data == "ul" || parent.Data == "ol" {
			prefix = ""
			break
		}
	}
	if prefix != "" && w.gap != "\n\n" {
		w.gap = "\n"
	}
	// Keep the task marker outside any formatting inherited from its label.
	marks := w.marks
	w.marks = nil
	if slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "checked" }) {
		w.emit(prefix + "[x]")
	} else {
		w.emit(prefix + "[ ]")
	}
	w.marks = marks
	w.gap = " "
}

// A delimiter must be wider than every backtick run in the code.
func codeFence(code string, width int) string {
	run := 0
	for _, c := range code {
		if c == '`' {
			run++
			width = max(width, run+1)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", width)
}

func codeSpan(code string) string {
	if code == "" {
		return ""
	}
	fence := codeFence(code, 1)
	if strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") ||
		strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.Trim(code, " ") != "" {
		code = " " + code + " "
	}
	return fence + code + fence
}

func (w *pasteWriter) code(n *html.Node) {
	var b strings.Builder
	block := n.Data == "pre"
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			b.WriteString(child.Data)
		} else if child.Type == html.ElementNode {
			switch child.Data {
			case "br":
				b.WriteByte('\n')
			case "pre":
				block = true
			}
		}
	}
	code := b.String()
	if block && w.cell {
		// GFM tables accept inline code only. Put line breaks outside
		// the spans so they don't become literal text in the cell.
		lines := strings.Split(strings.TrimSuffix(code, "\n"), "\n")
		for i, line := range lines {
			lines[i] = codeSpan(line)
		}
		w.gap = "\n"
		w.emit(strings.Join(lines, "<br>"))
		w.gap = "\n"
	} else if block {
		fence := codeFence(code, 3)
		marks := w.marks
		w.marks, w.gap = nil, "\n\n"
		w.emit(fence + "\n" + strings.TrimSuffix(code, "\n") + "\n" + fence)
		w.marks, w.gap = marks, "\n\n"
	} else if code != "" {
		// Join consecutive spans even across equivalent HTML wrappers.
		// Writing each immediately would leave literal backticks in between.
		if w.inlineCode.Len() == 0 || w.gap != "" || !slices.Equal(w.marks, w.open) {
			w.prefix("`")
		}
		w.inlineCode.WriteString(strings.ReplaceAll(code, "\n", " "))
	}
}

func (w *pasteWriter) block(n *html.Node) {
	marks := w.marks
	w.marks, w.gap = nil, "\n\n"
	switch n.Data {
	case "hr":
		w.emit("* * *")
	case "blockquote":
		text := pasteChildren(n, marks...)
		w.emit("> " + strings.ReplaceAll(text, "\n", "\n> "))
	case "ol", "ul":
		w.list(n, marks)
	case "table":
		w.table(n)
	default: // Heading
		title := strings.Join(strings.Fields(pasteChildren(n, marks...)), " ")
		if strings.HasSuffix(title, "#") && !strings.HasSuffix(title, "\\#") {
			title = title[:len(title)-1] + "\\#"
		}
		if title != "" {
			w.emit(strings.Repeat("#", int(n.Data[1]-'0')) + " " + title)
		}
	}
	w.marks, w.gap = marks, "\n\n"
}

func (w *pasteWriter) list(n *html.Node, marks []string) {
	num, err := strconv.Atoi(attribute(n, "start"))
	if err != nil {
		num = 1
	}
	item := pasteWriter{marks: marks}
	flush := func() {
		text := item.finish()
		item = pasteWriter{marks: marks}
		if text == "" {
			return
		}
		marker := "- "
		if n.Data == "ol" {
			marker = strconv.Itoa(num) + ". "
			num++
		}
		indent := "\n" + strings.Repeat(" ", len(marker))
		w.emit(marker + strings.ReplaceAll(text, "\n", indent))
		w.gap = "\n"
	}
	// Clipboard fragments sometimes put a sublist beside the preceding
	// item. Keep it attached to that item even without a wrapping <li>.
	for child := range n.ChildNodes() {
		if child.Type == html.ElementNode && child.Data == "li" {
			flush()
			item.children(child)
		} else {
			item.node(child)
		}
	}
	flush()
}

var cellBreaks = strings.NewReplacer("  \n", "<br>", "\n", "<br>")

func (w *pasteWriter) table(n *html.Node) {
	// For layout tables, preserve embedded tables and lists as independent
	// blocks. GFM only allows inline content inside cells.
	var rows []*html.Node
	var caption *html.Node
	for child := range n.Descendants() {
		if child.Type == html.ElementNode {
			switch child.Data {
			case "table", "ul", "ol", "blockquote", "hr", "h1", "h2", "h3", "h4", "h5", "h6":
				w.children(n)
				return
			case "caption":
				caption = child
			case "tr":
				rows = append(rows, child)
			}
		}
	}
	t := Table{EOL: "\n"}
	for _, tr := range rows {
		var row []string
		for c := range tr.ChildNodes() {
			if c.Type != html.ElementNode || c.Data != "th" && c.Data != "td" {
				continue
			}
			row = append(row, cellBreaks.Replace(pasteChildren(c)))
			if len(row) > len(t.Align) {
				align := "---"
				if len(t.Cells) == 0 {
					switch strings.ToLower(attribute(c, "align")) {
					case "left":
						align = ":---"
					case "center":
						align = ":---:"
					case "right":
						align = "---:"
					}
				}
				t.Align = append(t.Align, align)
			}
		}
		if len(row) != 0 {
			t.Cells = append(t.Cells, row)
		}
	}
	if len(t.Cells) > 0 {
		// GFM requires a full header and pads short body rows itself.
		for len(t.Cells[0]) < len(t.Align) {
			t.Cells[0] = append(t.Cells[0], "")
		}
		t.rebuild()
		w.emit(t.Markdown())
	}
	if caption != nil {
		w.gap = "\n\n"
		w.children(caption)
	}
}
