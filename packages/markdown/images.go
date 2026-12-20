package markdown

import (
	"regexp"
	"strconv"
	"strings"

	"dense.notes/packages/pictures"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func imageWidth(title string) int {
	if value, ok := strings.CutPrefix(title, "width="); ok && strings.HasSuffix(value, "%") {
		if width, err := strconv.Atoi(strings.TrimSuffix(value, "%")); err == nil && width > 0 && width <= 100 {
			return width
		}
	}
	return 100
}

// Images collects real references in document order, including references
// inside tables and via link definitions. A literal example in a code block
// must not publish a local attachment or block sync with a missing file.
func Images(source string) []string {
	if !strings.Contains(source, "images/") {
		return nil
	}
	doc := parser.Parse(text.NewReader([]byte(source)))
	seen := make(map[string]bool)
	var paths []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var path string
		switch n := n.(type) {
		case *ast.Image:
			path = string(n.Destination)
		case *ast.Link:
			path = string(n.Destination)
		default:
			return ast.WalkContinue, nil
		}
		if !seen[path] && pictures.ValidPath(path) {
			seen[path] = true
			paths = append(paths, path)
		}
		return ast.WalkContinue, nil
	})
	return paths
}

// InsertImage keeps existing text and places the caret at the new block.
// This also allows repeated insertions to keep the user's selection order.
func InsertImage(source string, start, end int, path string) Edit {
	if !pictures.ValidPath(path) || min(start, end) < 0 || max(start, end) > len(source) {
		return Edit{Text: source}
	}
	e := Edit{source, min(start, end), max(start, end)}
	return e.insertBlock(`![Image](`+path+` "width=100%")`, 0)
}

var imageLink = regexp.MustCompile(`^!\[(?:\\.|[^\]\\\r\n])*\]\([ \t]*(images/[a-f0-9-]{36}\.[a-z]+)(?:[ \t]+["']width=[0-9]+%["'])?[ \t]*\)`)

// ResizeImage changes only the width title on a managed image. The caller
// passes a Block.Start or Run.Start. Keep custom titles and links intact.
func ResizeImage(source string, start, width int) Edit {
	if start < 0 || start > len(source) {
		return Edit{Text: source}
	}
	e := Edit{source, start, start}
	if width <= 0 || width > 100 {
		return e
	}
	line := strings.TrimLeft(source[start:], " \t")
	match := imageLink.FindStringSubmatchIndex(line)
	if match == nil || !pictures.ValidPath(line[match[2]:match[3]]) {
		return e
	}
	title := ` "width=` + strconv.Itoa(width) + `%")`
	e.Text = source[:len(source)-len(line)+match[3]] + title + line[match[1]:]
	return e
}
