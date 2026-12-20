package markdown

import (
	"regexp"
	"slices"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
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
	conv := converter.NewConverter(converter.WithPlugins(
		base.NewBasePlugin(),
		commonmark.NewCommonmarkPlugin(
			commonmark.WithListEndComment(false),
			commonmark.WithLinkEmptyHrefBehavior(commonmark.LinkBehaviorSkip),
		),
		strikethrough.NewStrikethroughPlugin(),
		table.NewTablePlugin(table.WithHeaderPromotion(true), table.WithNewlineBehavior(table.NewlineBehaviorPreserve)),
	))
	conv.Register.RendererFor("input", converter.TagTypeInline, checkbox, converter.PriorityEarly)
	out, err := conv.ConvertNode(doc)
	if err != nil || len(out) == 0 {
		return plain
	}
	return string(out)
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

// Keep only structural attributes and supported destinations. Do this before
// conversion so no style or class can influence the generated Markdown.
func clean(node *html.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == html.ElementNode {
			switch child.Data {
			case "head", "script", "style", "template", "iframe", "object", "noscript", "svg", "textarea":
				node.RemoveChild(child)
				child = next
				continue
			}
			child.Attr = slices.DeleteFunc(child.Attr, func(a html.Attribute) bool {
				switch a.Key {
				case "href", "src":
					return link(a.Val) == ""
				case "alt", "type", "checked", "start", "align":
					return false
				}
				return true
			})
			clean(child)
			// Editors can put a checkbox immediately before its label's
			// paragraph. Keep both on the same Markdown task line.
			if node.Data == "li" && child.Data == "input" {
				p := next
				for p != nil && p.Type == html.TextNode && strings.TrimSpace(p.Data) == "" {
					p = p.NextSibling
				}
				if p != nil && p.Type == html.ElementNode && p.Data == "p" {
					node.RemoveChild(child)
					p.InsertBefore(child, p.FirstChild)
				}
			}
		}
		child = next
	}
}

func checkbox(_ converter.Context, w converter.Writer, input *html.Node) converter.RenderStatus {
	var task, checked bool
	for _, a := range input.Attr {
		switch a.Key {
		case "type":
			task = strings.EqualFold(a.Val, "checkbox")
		case "checked":
			checked = true
		}
	}
	if task {
		inList := false
		for parent := range input.Ancestors() {
			if parent.Data == "ul" || parent.Data == "ol" {
				inList = true
				break
			}
		}
		if !inList {
			w.WriteString("\n- ")
		}
		if checked {
			w.WriteString("[x]")
		} else {
			w.WriteString("[ ]")
		}
		if next := input.NextSibling; next == nil || next.Type != html.TextNode || !strings.HasPrefix(next.Data, " ") {
			w.WriteByte(' ')
		}
	}
	return converter.RenderSuccess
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
