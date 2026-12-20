package markdown

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	gfm "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Table is the editable source of one GFM table. Cells contain inline
// Markdown, with literal pipes shown without the table escape. Row zero is
// the header. Align preserves the original separator for each column. Edit
// through Apply to keep the byte offsets and source in sync.
type Table struct {
	Cells  [][]string
	Starts [][]int
	Align  []string
	Prefix string
	EOL    string
	source string
}

var alignment = regexp.MustCompile(`^:?-+:?$`)

// ReadTable accepts a block's exact source range. Refuse ambiguous or
// overfull rows instead of losing text that GFM rendering would omit.
func ReadTable(source string) *Table {
	t := &Table{source: source, EOL: newline(source)}
	lines := strings.Split(source, t.EOL)
	if len(lines) < 2 || !strings.Contains(lines[1], "|") && !strings.Contains(lines[1], ":") {
		return nil
	}
	header := linePrefix.FindStringSubmatch(lines[0])
	if lineStyle(header) != "" {
		return nil // A list marker needs different indentation on following rows.
	}
	t.Prefix = header[1]
	for _, line := range lines {
		if !strings.HasPrefix(line, t.Prefix) {
			if strings.Contains(t.Prefix, ">") {
				return nil
			}
			t.Prefix = ""
			break
		}
	}
	t.Align, _ = tableRow(lines[1][len(t.Prefix):], 0)
	for _, col := range t.Align {
		if !alignment.MatchString(col) {
			return nil
		}
	}

	offset := 0
	for i, line := range lines {
		value := line[len(t.Prefix):]
		if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\r\n") {
			return nil
		}
		if i != 1 {
			cells, starts := tableRow(value, offset+len(t.Prefix))
			if len(cells) > len(t.Align) {
				return nil
			}
			// GFM fills omitted cells at the end of a short row.
			for len(cells) < len(t.Align) {
				cells = append(cells, "")
				starts = append(starts, offset+len(line))
			}
			t.Cells = append(t.Cells, cells)
			t.Starts = append(t.Starts, starts)
		}
		offset += len(line) + len(t.EOL)
	}
	return t
}

// Match the renderer's pipe handling, including escaped pipes in code spans.
// Keep all inline markup so editing a neighbor cannot flatten bold or links.
func tableRow(line string, offset int) ([]string, []int) {
	row := strings.Trim(line, " \t")
	offset += len(line) - len(strings.TrimLeft(line, " \t"))
	if strings.HasPrefix(row, "|") {
		row = row[1:]
		offset++
	}
	if !strings.HasSuffix(row, "\\|") {
		row = strings.TrimSuffix(row, "|")
	}
	var cells []string
	var starts []int
	start := 0
	for i := 0; i <= len(row); i++ {
		if i < len(row) && (row[i] != '|' || i > 0 && row[i-1] == '\\') {
			continue
		}
		raw := row[start:i]
		value := strings.Trim(raw, " \t")
		pad := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if value == "" {
			pad /= 2
		}
		cells = append(cells, strings.ReplaceAll(value, "\\|", "|"))
		starts = append(starts, offset+start+pad)
		start = i + 1
	}
	return cells, starts
}

// Markdown returns the complete source for the table, without a final EOL.
func (t *Table) Markdown() string { return t.source }

// Apply edits one cell or inserts/removes a row or column at the current
// cell. The GFM header and at least one column must survive.
func (t *Table) Apply(action string, row, col int, value string) bool {
	if row < 0 || row >= len(t.Cells) || col < 0 || col >= len(t.Align) {
		return false
	}
	switch action {
	case "set":
		value = strings.ReplaceAll(value, "\r\n", "\n")
		value = strings.ReplaceAll(value, "\r", "\n")
		value = strings.ReplaceAll(value, "\n", "<br>")
		if value == t.Cells[row][col] {
			return true
		}
		t.Cells[row][col] = value
	case "addRow":
		t.Cells = slices.Insert(t.Cells, row+1, make([]string, len(t.Align)))
	case "removeRow":
		if row == 0 {
			return false
		}
		t.Cells = slices.Delete(t.Cells, row, row+1)
	case "addColumn":
		t.Align = slices.Insert(t.Align, col+1, "---")
		for i, cells := range t.Cells {
			t.Cells[i] = slices.Insert(cells, col+1, "")
		}
	case "removeColumn":
		if len(t.Align) == 1 {
			return false
		}
		t.Align = slices.Delete(t.Align, col, col+1)
		for i, cells := range t.Cells {
			t.Cells[i] = slices.Delete(cells, col, col+1)
		}
	default:
		return false
	}
	t.rebuild()
	return true
}

func (t *Table) rebuild() {
	var out strings.Builder
	t.Starts = make([][]int, len(t.Cells))
	for row, cells := range t.Cells {
		if row > 0 {
			out.WriteString(t.EOL)
		}
		out.WriteString(t.Prefix)
		out.WriteByte('|')
		t.Starts[row] = make([]int, len(cells))
		for col, cell := range cells {
			out.WriteByte(' ')
			t.Starts[row][col] = out.Len()
			out.WriteString(strings.ReplaceAll(cell, "|", "\\|"))
			out.WriteString(" |")
		}
		if row == 0 {
			out.WriteString(t.EOL)
			out.WriteString(t.Prefix)
			out.WriteString("| " + strings.Join(t.Align, " | ") + " |")
		}
	}
	t.source = out.String()
}

// CellAt maps a source caret to the nearest preceding cell start.
func (t *Table) CellAt(offset int) (row, col int) {
	for i, starts := range t.Starts {
		for j, pos := range starts {
			if pos > offset {
				return row, col
			}
			row, col = i, j
		}
	}
	return row, col
}

func (t *Table) CellOffset(row, col int) int { return t.Starts[row][col] }

// SourceOffset translates a UTF-8 byte offset in a cell to the corresponding
// byte in the block source, accounting for the backslashes in escaped pipes.
func (t *Table) SourceOffset(row, col, pos int) int {
	value := t.Cells[row][col]
	pos = min(len(value), max(pos, 0))
	for pos < len(value) && !utf8.RuneStart(value[pos]) && pos > 0 {
		pos--
	}
	return t.CellOffset(row, col) + pos + strings.Count(value[:pos], "|")
}

func (e Edit) insertTable() Edit {
	t := Table{Cells: [][]string{{"", ""}, {"", ""}}, Align: []string{"---", "---"}, EOL: newline(e.Text)}
	t.rebuild()
	return e.insertBlock(t.Markdown(), t.CellOffset(0, 0))
}

// Keep new tables and pictures outside the current grid or code block. A
// link inserted inside a fence would not be a real image reference, so it
// would be missing from Git and exports. Insert before an unfinished fence
// to leave its contents and syntax untouched.
func insertionOffset(source string, pos int) int {
	data := []byte(source)
	at := lineEnd(data, pos)
	doc := parser.Parse(text.NewReader(data))
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node.(type) {
		case *gfm.Table, *ast.CodeBlock, *ast.FencedCodeBlock:
			start, end := blockRange(data, node)
			if pos < start || pos > end {
				return ast.WalkSkipChildren, nil
			}
			at = end
			if fence, ok := node.(*ast.FencedCodeBlock); ok {
				// Goldmark excludes the closing fence from the content lines.
				last := fence.Pos()
				if lines := fence.Lines(); lines.Len() > 0 {
					last = lines.At(lines.Len() - 1).Start
				}
				if strings.TrimSpace(source[lineEnd(data, last):end]) == "" {
					at = start
				}
			}
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return at
}

// Insert below the active line without discarding any selected text.
func (e Edit) insertBlock(block string, caret int) Edit {
	eol := newline(e.Text)
	at := insertionOffset(e.Text, e.End)
	before, after := e.Text[:at], e.Text[at:]
	if before != "" {
		if !strings.HasSuffix(before, "\n") {
			before += eol
		}
		if !strings.HasSuffix(before, eol+eol) {
			before += eol
		}
	}
	if after != "" {
		if !strings.HasPrefix(after, eol) {
			after = eol + after
		}
		if !strings.HasPrefix(after, eol+eol) {
			after = eol + after
		}
	}
	pos := len(before) + caret
	return Edit{before + block + after, pos, pos}
}
