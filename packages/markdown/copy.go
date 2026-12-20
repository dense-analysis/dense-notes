package markdown

import (
	"bytes"
	"encoding/base64"
	"strings"

	"dense.notes/packages/diagrams"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// InlineSelection returns the Markdown for a selection in the visible editor.
func InlineSelection(source string, start, end int) string {
	return Inline(source).Selection(start, end)
}

// Selection closes styles at the selection edges. Only copy visible text
// inside the selection, even when the same words occur more than once.
func (r *Rich) Selection(start, end int) string {
	start, end = clampOffset(r.Text, min(start, end)), clampOffset(r.Text, max(start, end))
	if start == end {
		return ""
	}
	if start == 0 && end == len(r.Text) {
		return r.source
	}
	if len(r.edges) == 0 {
		return r.Text[start:end]
	}
	// A clipped emphasis marker cannot enclose a leading or trailing
	// space. Keep the spaces in the selection, outside the new markers.
	value := r.Text[start:end]
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return value
	}
	from := start + strings.Index(value, trimmed)
	to := from + len(trimmed)
	var out strings.Builder
	last := start
	for _, e := range r.edges {
		if e.span.start >= to || e.span.end <= from {
			continue
		}
		pos := max(from, min(to, e.pos))
		out.WriteString(r.Text[last:pos])
		out.WriteString(e.mark)
		last = pos
	}
	out.WriteString(r.Text[last:end])
	return out.String()
}

var clipboardMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(goldhtml.WithHardWraps(),
		renderer.WithNodeRenderers(util.Prioritized(copyRenderer{}, 50))),
)

// CopyHTML renders just the selected Markdown as a portable HTML fragment.
// Only diagrams drawn locally may supply an embedded picture.
func CopyHTML(source string) string {
	html, _ := CopyFormatted(source)
	return html
}

// CopyFormatted offers a single diagram as both HTML and a native PNG.
// A mixed selection keeps its text and diagrams together in the HTML.
func CopyFormatted(source string) (string, []byte) {
	data := []byte(source)
	doc := clipboardMarkdown.Parser().Parse(text.NewReader(data))
	if doc.ChildCount() == 1 {
		if png := diagramPNG(data, doc.FirstChild()); png != nil {
			return DiagramHTML(png), png
		}
	}
	var out bytes.Buffer
	if err := clipboardMarkdown.Renderer().Render(&out, data, doc); err != nil {
		return "", nil
	}
	return strings.TrimSpace(out.String()), nil
}

// CopyPNG returns no data for a mixed selection or an unfinished drawing.
func CopyPNG(source string) []byte {
	data := []byte(source)
	doc := clipboardMarkdown.Parser().Parse(text.NewReader(data))
	if doc.ChildCount() != 1 {
		return nil
	}
	return diagramPNG(data, doc.FirstChild())
}

func diagramPNG(source []byte, node ast.Node) []byte {
	f, ok := node.(*ast.FencedCodeBlock)
	if !ok || !bytes.EqualFold(f.Language(source), []byte("mermaid")) {
		return nil
	}
	code := strings.ReplaceAll(string(f.Lines().Value(source)), "\r\n", "\n")
	png, _ := diagrams.PNG(strings.TrimSuffix(code, "\n"))
	return png
}

// DiagramHTML embeds an existing local PNG preview without rerendering it.
func DiagramHTML(png []byte) string {
	return `<img alt="Mermaid diagram" src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(png) + `">`
}

type copyRenderer struct{}

func (copyRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	for _, k := range []ast.NodeKind{ast.KindImage, ast.KindLink, ast.KindAutoLink, ast.KindHTMLBlock, ast.KindRawHTML, ast.KindFencedCodeBlock} {
		reg.Register(k, copyNode)
	}
}

func copyNode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	switch n := node.(type) {
	case *ast.FencedCodeBlock:
		if entering {
			if png := diagramPNG(source, n); png != nil {
				w.WriteString(DiagramHTML(png))
			} else {
				// A diagram that cannot render remains copyable as code.
				w.WriteString("<pre><code>")
				w.Write(util.EscapeHTML(n.Lines().Value(source)))
				w.WriteString("</code></pre>")
			}
		}
	case *ast.Link:
		if dest := link(string(util.URLEscape(n.Destination, true))); dest != "" {
			if entering {
				w.WriteString(`<a href="`)
				w.Write(util.EscapeHTML([]byte(dest)))
				w.WriteString(`">`)
			} else {
				w.WriteString("</a>")
			}
		}
	case *ast.AutoLink:
		if entering {
			dest := string(util.URLEscape(n.URL(source), false))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(dest), "mailto:") {
				dest = "mailto:" + dest
			}
			if link(dest) != "" {
				w.WriteString(`<a href="`)
				w.Write(util.EscapeHTML([]byte(dest)))
				w.WriteString(`">`)
			}
			w.Write(util.EscapeHTML(n.Label(source)))
			if link(dest) != "" {
				w.WriteString("</a>")
			}
		}
	case *ast.Image:
		// Render the alt text's inline nodes instead of an <img>.
		if entering && !n.HasChildren() {
			w.WriteString("Image")
		}
	case *ast.RawHTML:
		if entering {
			switch strings.ToLower(string(n.Segments.Value(source))) {
			case "<br>", "<br/>", "<br />":
				w.WriteString("<br>")
			}
		}
	case *ast.HTMLBlock:
		if entering {
			value := string(n.Lines().Value(source))
			if n.HasClosure() {
				value += string(n.ClosureLine.Value(source))
			}
			w.Write(util.EscapeHTML([]byte(htmlText(value))))
		}
	}
	return ast.WalkContinue, nil
}
