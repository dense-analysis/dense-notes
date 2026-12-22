// Package markdown turns note source into native view data for both clients.
package markdown

import (
	"bufio"
	"bytes"
	"html"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"dense.notes/packages/pictures"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gfm "github.com/yuin/goldmark/extension/ast"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type Run struct {
	Start  int // Byte offset of this run's content in the Markdown source.
	Text   string
	Bold   bool
	Italic bool
	Strike bool
	Code   bool
	URL    string
	Image  string `json:",omitempty"`
	Width  int    `json:",omitempty"`
}

type Block struct {
	Start   int // Inclusive byte index of the first line, including list/quote markers.
	End     int // Excludes the final newline except inside an open fence.
	Kind    string
	Level   int
	Depth   int
	Marker  string
	Prefix  int // Length of the ASCII marker and indentation before a label.
	Checked bool
	Offset  int // Byte index of the space or x inside a task checkbox.
	Runs    []Run
	Rows    [][][]Run // Header first, then body rows. Each cell has inline runs.
	Align   []string
	Image   string `json:",omitempty"`
	Width   int    `json:",omitempty"`
}

var parser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote)).Parser()

// Only count GFM tasks, ignoring checkbox examples in prose and code.
func checklistCounts(source string) (int, int) {
	if !strings.Contains(source, "[") {
		return 0, 0
	}
	doc := parser.Parse(text.NewReader([]byte(source)))
	checked, total := 0, 0
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if task, ok := n.(*gfm.TaskCheckBox); ok && entering {
			total++
			if task.IsChecked {
				checked++
			}
		}
		return ast.WalkContinue, nil
	})
	return checked, total
}

// ChecklistProgress is the fraction of tasks checked, or -1 for no tasks.
func ChecklistProgress(source string) float64 {
	checked, total := checklistCounts(source)
	if total == 0 {
		return -1
	}
	return float64(checked) / float64(total)
}

func ChecklistSummary(source string) string {
	checked, total := checklistCounts(source)
	if total == 0 {
		return ""
	}
	return strconv.Itoa(checked) + " of " + strconv.Itoa(total) + " checked"
}

func Parse(source string) []Block {
	data := []byte(source)
	doc := parser.Parse(text.NewReader(data))
	out := []Block{}
	renderBlocks(&out, data, doc, 0, "", false)
	return out
}

func lineEnd(data []byte, pos int) int {
	if i := bytes.IndexByte(data[pos:], '\n'); i >= 0 {
		end := pos + i
		if end > 0 && data[end-1] == '\r' {
			end--
		}
		return end
	}
	return len(data)
}

// Goldmark excludes the closing fence from the content lines. Only a
// closed block has non-whitespace after its final line inside blockRange.
func hasClosingFence(data []byte, fence *ast.FencedCodeBlock, end int) bool {
	last := fence.Pos()
	if lines := fence.Lines(); lines.Len() > 0 {
		last = lines.At(lines.Len() - 1).Start
	}
	return len(bytes.TrimSpace(data[lineEnd(data, last):end])) != 0
}

// Goldmark's segments hold the content, without block markers. Extend them
// to whole source lines so editing a rendered block also edits its syntax.
func blockRange(data []byte, node ast.Node) (int, int) {
	pos := min(len(data), max(0, node.Pos()))
	start := bytes.LastIndexByte(data[:pos], '\n') + 1
	last := pos
	lines := node.Lines()
	if lines.Len() > 0 {
		last = max(last, lines.At(lines.Len()-1).Start)
	}
	end := lineEnd(data, last)
	next := func() int {
		if i := bytes.IndexByte(data[end:], '\n'); i >= 0 {
			return end + i + 1
		}
		return len(data)
	}
	switch n := node.(type) {
	case *ast.Heading:
		if lines.Len() > 0 && pos == lines.At(0).Start {
			// A setext heading has an extra line of = or - characters.
			end = lineEnd(data, next())
		}
	case *ast.HTMLBlock:
		if n.HasClosure() {
			end = lineEnd(data, n.ClosureLine.Start)
		}
	case *ast.FencedCodeBlock:
		// The closing fence is absent from Lines, including for an empty block.
		at := next()
		stop := lineEnd(data, at)
		fence := bytes.TrimLeft(data[at:stop], " \t>")
		if len(fence) >= 3 && pos < len(data) && fence[0] == data[pos] {
			end = stop
		} else if at == len(data) {
			// After Enter in an unfinished fence the empty line is still
			// code. Keep the caret inside the literal editor until the
			// user closes the fence, including in a Mermaid block.
			end = at
		}
	case *gfm.Table:
		if n.ChildCount() == 1 {
			end = lineEnd(data, next()) // Header and separator without body rows.
		} else {
			end = lineEnd(data, n.LastChild().Pos())
		}
	}
	return start, end
}

func renderBlocks(out *[]Block, data []byte, parent ast.Node, depth int, marker string, quote bool) {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		block := Block{Depth: depth, Marker: marker}
		// Only the first block bears the list marker. Every subsequent
		// block, including a sublist after a quote, belongs one level in.
		if marker != "" {
			marker = ""
			depth++
		}
		switch n := node.(type) {
		case *ast.List:
			number := n.Start
			for item := n.FirstChild(); item != nil; item = item.NextSibling() {
				label := "•"
				if n.IsOrdered() {
					label = strconv.Itoa(number) + string(n.Marker)
					number++
				}
				// An empty marker has no text node to carry its label.
				// This also covers a sublist starting on a later line.
				child := item.FirstChild()
				if child == nil || child.Kind() == ast.KindList && child.Pos() > lineEnd(data, item.Pos()) {
					start, end := blockRange(data, item)
					*out = append(*out, Block{
						Kind: "item", Depth: depth, Marker: label,
						Start: start, End: end, Prefix: end - start,
					})
				}
				renderBlocks(out, data, item, depth, label, quote)
			}
			continue
		case *ast.Blockquote:
			renderBlocks(out, data, n, block.Depth, block.Marker, true)
			continue
		case *gfm.FootnoteList:
			*out = append(*out, Block{Kind: "rule", Start: len(data), End: len(data)})
			renderBlocks(out, data, n, depth, "", false)
			continue
		case *gfm.Footnote:
			renderBlocks(out, data, n, depth, "["+strconv.Itoa(n.Index)+"]", false)
			continue
		case *ast.ThematicBreak:
			block.Kind = "rule"
		case *ast.Heading:
			block.Kind, block.Level = "heading", n.Level
			block.Runs = inline(data, n)
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			block.Kind = "code"
			if fence, ok := node.(*ast.FencedCodeBlock); ok && bytes.EqualFold(fence.Language(data), []byte("mermaid")) {
				block.Kind = "mermaid"
			}
			code := strings.ReplaceAll(string(n.Lines().Value(data)), "\r\n", "\n")
			code = strings.TrimSuffix(code, "\n")
			start := n.Pos()
			if n.Lines().Len() != 0 {
				start = n.Lines().At(0).Start
			}
			block.Runs = []Run{{Start: start, Text: code, Code: true}}
		case *gfm.Table:
			block.Kind = "table"
			for _, a := range n.Alignments {
				if a == gfm.AlignNone {
					a = gfm.AlignLeft
				}
				block.Align = append(block.Align, a.String())
			}
			for row := n.FirstChild(); row != nil; row = row.NextSibling() {
				cells := [][]Run{}
				for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
					cells = append(cells, inline(data, cell))
				}
				block.Rows = append(block.Rows, cells)
			}
		case *ast.HTMLBlock:
			// Preserve readable content without interpreting raw HTML as a widget.
			value := string(n.Lines().Value(data))
			if n.HasClosure() {
				value += string(n.ClosureLine.Value(data))
			}
			body := htmlText(value)
			if body == "" {
				continue
			}
			block.Kind = "paragraph"
			block.Runs = []Run{{Start: n.Pos(), Text: body}}
		case *ast.Paragraph, *ast.TextBlock:
			block.Runs = inline(data, n)
			if task, ok := n.FirstChild().(*gfm.TaskCheckBox); ok {
				block.Kind, block.Checked, block.Offset = "task", task.IsChecked, task.Pos()+1
			} else if block.Marker != "" {
				block.Kind = "item"
			} else if quote {
				block.Kind = "quote"
			} else if len(block.Runs) == 1 && block.Runs[0].Image != "" && n.FirstChild().Kind() == ast.KindImage && n.ChildCount() == 1 {
				block.Kind = "image"
				block.Image, block.Width = block.Runs[0].Image, block.Runs[0].Width
			} else {
				block.Kind = "paragraph"
			}
		default:
			continue
		}
		block.Start, block.End = blockRange(data, node)
		switch block.Kind {
		case "task":
			label := block.Offset + 2
			if label < block.End && (data[label] == ' ' || data[label] == '\t') {
				label++
			}
			block.Prefix = label - block.Start
		case "item", "heading":
			match := linePrefix.FindSubmatch(data[block.Start:block.End])
			if len(match[2]) != 0 || len(match[4]) != 0 {
				block.Prefix = len(match[0])
			}
		}
		if block.Kind == "paragraph" || block.Kind == "task" || block.Kind == "item" {
			block = separateImages(out, data, block)
			if block.Start >= block.End {
				continue
			}
		}
		*out = append(*out, block)
	}
}

// Typing on the blank line above or below a picture can turn its line
// into part of a paragraph or list item. Keep a managed image on its own
// line independently editable. Inline links still belong to the text.
func separateImages(out *[]Block, data []byte, block Block) Block {
	for i := 0; i < len(block.Runs); i++ {
		run := block.Runs[i]
		if run.Image == "" {
			continue
		}
		start := bytes.LastIndexByte(data[:run.Start], '\n') + 1
		end := lineEnd(data, run.Start)
		line := bytes.TrimSpace(data[start:end])
		if !bytes.Equal(imageLink.Find(line), line) {
			continue
		}
		if start > block.Start {
			before := block
			before.End = start - 1
			if before.End > block.Start && data[before.End-1] == '\r' {
				before.End--
			}
			before.Runs = block.Runs[:i]
			if i > 0 {
				last := &before.Runs[i-1]
				last.Text = strings.TrimSuffix(last.Text, "\n")
				if last.Text == "" {
					before.Runs = before.Runs[:i-1]
				}
			}
			*out = append(*out, before)
		}
		*out = append(*out, Block{Kind: "image", Start: start, End: end, Image: run.Image,
			Width: run.Width, Runs: []Run{run}})
		next := end
		if end < block.End {
			next = end + bytes.IndexByte(data[end:], '\n') + 1
		}
		rest := block.Runs[i+1:]
		for len(rest) > 0 && rest[0].Start < next {
			rest = rest[1:]
		}
		block = Block{Kind: "paragraph", Start: next, End: block.End, Runs: rest, Depth: block.Depth}
		i = -1
	}
	return block
}

func unescape(v []byte) string {
	if !bytes.ContainsRune(v, '&') {
		return string(util.UnescapePunctuations(v))
	}
	// Resolve references and backslash escapes in one pass so that an
	// escaped ampersand cannot start a new entity. Keep only plain text.
	var out strings.Builder
	w := bufio.NewWriterSize(&out, 128)
	goldhtml.DefaultWriter.Write(w, v)
	_ = w.Flush()
	return html.UnescapeString(out.String())
}

func inline(data []byte, parent ast.Node) []Run {
	runs := []Run{}
	var visit func(ast.Node, Run)
	visit = func(node ast.Node, style Run) {
		if pos := node.Pos(); pos >= 0 {
			style.Start = pos
		}
		switch n := node.(type) {
		case *ast.Text:
			v := n.Value(data)
			if style.Code {
				style.Text = strings.ReplaceAll(string(v), "\r\n", " ")
				style.Text = strings.ReplaceAll(style.Text, "\n", " ")
			} else if n.IsRaw() {
				style.Text = string(v)
			} else {
				style.Text = unescape(v)
			}
			if n.HardLineBreak() || n.SoftLineBreak() {
				style.Text += "\n"
			}
		case *ast.String:
			style.Text = string(n.Value)
		case *ast.Emphasis:
			if n.Level == 2 {
				style.Bold = true
			} else {
				style.Italic = true
			}
		case *gfm.Strikethrough:
			style.Strike = true
		case *ast.CodeSpan:
			style.Code = true
		case *ast.Link:
			style.URL = link(string(util.URLEscape(n.Destination, true)))
		case *ast.Image:
			if path := string(n.Destination); pictures.ValidPath(path) {
				style.Image = path
				style.Width = imageWidth(string(n.Title))
				var alt strings.Builder
				for child := n.FirstChild(); child != nil; child = child.NextSibling() {
					for _, run := range inline(data, child) {
						alt.WriteString(run.Text)
					}
				}
				style.Text = alt.String()
				if style.Text == "" {
					style.Text = "Image"
				}
				break
			}
			// Render linked alt text. Loading remote media would disclose note views.
			style.URL = link(string(util.URLEscape(n.Destination, true)))
			if !n.HasChildren() {
				style.Text = "Image"
			}
		case *ast.AutoLink:
			style.Text = string(n.Label(data))
			// Autolinks may include an opening bracket or leading delimiter.
			if style.Start < len(data) && bytes.HasPrefix(data[style.Start+1:], n.Label(data)) {
				style.Start++
			}
			target := string(n.URL(data))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(target), "mailto:") {
				target = "mailto:" + target
			}
			style.URL = link(target)
		case *gfm.FootnoteLink:
			style.Text = "[" + strconv.Itoa(n.Index) + "]"
		case *ast.RawHTML:
			switch strings.ToLower(string(n.Segments.Value(data))) {
			case "<br>", "<br/>", "<br />":
				style.Text = "\n"
			}
		}
		if style.Text != "" {
			runs = append(runs, style)
			return
		}
		for child := node.FirstChild(); child != nil; child = child.NextSibling() {
			visit(child, style)
		}
	}
	visit(parent, Run{})
	return runs
}

func link(target string) string {
	u, err := url.Parse(target)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https":
		if u.Hostname() != "" && u.User == nil {
			return u.String()
		}
	case "mailto":
		if strings.Contains(u.Opaque, "@") {
			return u.String()
		}
	}
	return ""
}

// Toggle changes only the checkbox character at an offset returned by Parse.
func Toggle(source string, offset int) string {
	if offset <= 0 || offset >= len(source)-1 || source[offset-1] != '[' || source[offset+1] != ']' {
		return source
	}
	switch source[offset] {
	case ' ', '\t':
		return source[:offset] + "x" + source[offset+1:]
	case 'x', 'X':
		return source[:offset] + " " + source[offset+1:]
	}
	return source
}

// Plain bounds the cost of refreshing a note list even for very long notes.
func Plain(source string) string {
	if len(source) > 2048 {
		end := 2048
		for end > 0 && !utf8.RuneStart(source[end]) {
			end--
		}
		source = source[:end]
	}
	var out strings.Builder
	write := func(runs []Run) {
		for _, run := range runs {
			out.WriteString(run.Text)
		}
		out.WriteByte(' ')
	}
	for _, block := range Parse(source) {
		write(block.Runs)
		for _, row := range block.Rows {
			for _, cell := range row {
				write(cell)
			}
		}
	}
	value := strings.Join(strings.Fields(out.String()), " ")
	if chars := []rune(value); len(chars) > 160 {
		return string(chars[:159]) + "…"
	}
	return value
}
