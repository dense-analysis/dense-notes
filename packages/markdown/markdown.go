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

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gfm "github.com/yuin/goldmark/extension/ast"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type Run struct {
	Text   string
	Bold   bool
	Italic bool
	Strike bool
	Code   bool
	URL    string
}

type Block struct {
	Kind    string
	Level   int
	Depth   int
	Marker  string
	Checked bool
	Offset  int // Byte index of the space or x inside a task checkbox.
	Runs    []Run
	Rows    [][][]Run // Header first, then body rows. Each cell has inline runs.
	Align   []string
}

var parser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote)).Parser()

func Parse(source string) []Block {
	data := []byte(source)
	doc := parser.Parse(text.NewReader(data))
	out := []Block{}
	renderBlocks(&out, data, doc, 0, "", false)
	return out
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
				renderBlocks(out, data, item, depth, label, quote)
			}
			continue
		case *ast.Blockquote:
			renderBlocks(out, data, n, block.Depth, block.Marker, true)
			continue
		case *gfm.FootnoteList:
			*out = append(*out, Block{Kind: "rule"})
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
			code := strings.ReplaceAll(string(n.Lines().Value(data)), "\r\n", "\n")
			code = strings.TrimSuffix(code, "\n")
			block.Runs = []Run{{Text: code, Code: true}}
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
			block.Runs = []Run{{Text: body}}
		case *ast.Paragraph, *ast.TextBlock:
			block.Runs = inline(data, n)
			if task, ok := n.FirstChild().(*gfm.TaskCheckBox); ok {
				block.Kind, block.Checked, block.Offset = "task", task.IsChecked, task.Pos()+1
			} else if block.Marker != "" {
				block.Kind = "item"
			} else if quote {
				block.Kind = "quote"
			} else {
				block.Kind = "paragraph"
			}
		default:
			continue
		}
		*out = append(*out, block)
	}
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
			if n.HardLineBreak() {
				style.Text += "\n"
			} else if n.SoftLineBreak() {
				style.Text += " "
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
			// Render linked alt text. Loading remote media would disclose note views.
			style.URL = link(string(util.URLEscape(n.Destination, true)))
			if !n.HasChildren() {
				style.Text = "Image"
			}
		case *ast.AutoLink:
			style.Text = string(n.Label(data))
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
