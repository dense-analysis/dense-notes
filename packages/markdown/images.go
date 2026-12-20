package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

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

// imageGap finds the separator around a line boundary. Include complete
// blank lines, leaving indentation and Markdown hard breaks with their text.
func imageGap(source string, at int) (left, right int) {
	left, right = at, at
	for left > 0 && source[left-1] == '\n' {
		left--
		if left > 0 && source[left-1] == '\r' {
			left--
		}
		start := strings.LastIndexByte(source[:left], '\n') + 1
		if strings.Trim(source[start:left], " \t") != "" {
			break
		}
		left = start
	}
	for right < len(source) {
		line, _, more := strings.Cut(source[right:], "\n")
		if strings.Trim(strings.TrimSuffix(line, "\r"), " \t") != "" {
			break
		}
		right += len(line)
		if more {
			right++
		}
	}
	return left, right
}

// MoveImage moves a standalone picture without rewriting its Markdown.
// Both positions refer to the original source. Drop before a line, after
// a block (Block.End), or at EOF. A drop in the same gap changes nothing.
func MoveImage(source string, start, target int) Edit {
	if start < 0 || start >= len(source) || !utf8.RuneStart(source[start]) {
		return Edit{Text: source}
	}
	unchanged := Edit{source, start, start}
	if target < 0 || target > len(source) || target < len(source) && !utf8.RuneStart(source[target]) ||
		target > 0 && target < len(source) && source[target-1] == '\r' && source[target] == '\n' {
		return unchanged
	}
	var image Block
	count := 0
	for _, b := range Parse(source) {
		if b.Kind == "image" {
			count++
			if b.Start == start {
				image = b
			}
		}
		if target > b.Start && target <= b.End {
			switch b.Kind {
			case "table", "heading":
				target = b.End
			case "code", "mermaid":
				// An unfinished fence extends to EOF. Drop above it.
				target = insertionOffset(source, target)
			}
		}
	}
	if image.Image == "" || target > 0 && target < len(source) && source[target-1] != '\n' &&
		source[target] != '\n' && !strings.HasPrefix(source[target:], "\r\n") {
		return unchanged
	}
	left, _ := imageGap(source, start)
	_, right := imageGap(source, image.End)
	if target >= left && target <= right {
		return unchanged
	}

	// Leave the wider separator between the picture's former neighbors.
	// At the edges keep any leading or trailing blank lines in place.
	leave, carry := source[left:start], source[image.End:right]
	if left > 0 && (right == len(source) || strings.Count(leave, "\n") < strings.Count(carry, "\n")) {
		leave, carry = carry, leave
	}
	from, to := imageGap(source, target)
	if target < left && to >= left || target > right && from <= right {
		return unchanged
	}
	var before, after string
	if target < left {
		before = source[:to]
		after = carry + source[to:left] + leave + source[right:]
	} else {
		before = source[:left] + leave + source[right:from] + carry
		after = source[from:]
	}

	// A table can consume the next line as a row, and a reference or
	// custom title can join an adjacent paragraph. Prefer the existing
	// spacing, adding a blank separator only if a picture would disappear.
	raw := source[start:image.End]
	for attempt := 0; attempt < 2; attempt++ {
		text := before + raw + after
		found, pictures := false, 0
		for _, b := range Parse(text) {
			if b.Kind == "image" {
				pictures++
				if b.Start == len(before) && b.End == len(before)+len(raw) && b.Image == image.Image {
					found = true
				}
			}
		}
		if found && pictures == count {
			return Edit{text, len(before), len(before)}
		}
		nl := newline(source)
		if before != "" && !strings.HasSuffix(before, nl+nl) {
			before += nl
		}
		if after != "" && !strings.HasPrefix(after, nl+nl) {
			after = nl + after
		}
	}
	return unchanged
}
