package markdown

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTableInsertion(t *testing.T) {
	for _, s := range []string{"", "before", "before\n", "before\nafter", "before\r\nafter", "before\n\nafter"} {
		pos := min(len(s), 6)
		edit := Format(s, 0, pos, "table")
		if s != "" && !strings.HasPrefix(edit.Text, "before") || strings.HasSuffix(s, "after") && !strings.HasSuffix(edit.Text, "after") {
			t.Errorf("lost text while inserting inside %q: %#v", s, edit)
		}
		tableFound := false
		for _, b := range Parse(edit.Text) {
			if b.Kind != "table" {
				continue
			}
			tableFound = true
			table := ReadTable(edit.Text[b.Start:b.End])
			if table == nil || len(b.Rows) != 2 || len(b.Rows[0]) != 2 || edit.Start != b.Start+table.CellOffset(0, 0) || edit.Start != edit.End {
				t.Fatalf("did not insert 2x2 table with caret in header: %#v", edit)
			}
		}
		if !tableFound {
			t.Fatalf("no table: %#v", edit)
		}
	}
}

func TestTableEditing(t *testing.T) {
	const source = "A | B | C\n:--- | :---: | ---:\n**hi** | z\\|1 | [there](https://example.org)\nshort"
	table := ReadTable(source)
	if table == nil || table.Markdown() != source || !slices.Equal(table.Cells[2], []string{"short", "", ""}) {
		t.Fatalf("could not read table: %#v", table)
	}
	if table.Cells[1][1] != "z|1" || source[table.SourceOffset(1, 1, 2)] != '1' {
		t.Fatalf("wrong escape handling: %#v", table)
	}
	if !table.Apply("set", 2, 1, "🙂 spaces | more\r\ntext") {
		t.Fatal("edit failed")
	}
	src := table.Markdown()
	if !strings.Contains(src, "🙂 spaces \\| more<br>text") {
		t.Fatalf("pipes or multiline input broke Markdown: %q", src)
	}
	b := Parse(src)[0]
	if len(b.Rows) != 3 || !b.Rows[1][0][0].Bold || joined(b.Rows[1][1]) != "z|1" ||
		b.Rows[1][2][0].URL != "https://example.org" || joined(b.Rows[2][1]) != "🙂 spaces | more\ntext" ||
		!slices.Equal(b.Align, []string{"left", "center", "right"}) {
		t.Fatalf("lost cell or alignment: %#v", b)
	}
	if read := ReadTable(src); !reflect.DeepEqual(read, table) {
		t.Fatalf("table changed on reload: %#v, want %#v", read, table)
	}

	if !table.Apply("addRow", 0, 0, "") || !table.Apply("addColumn", 0, 1, "") ||
		len(table.Cells) != 4 || len(table.Align) != 4 || table.Cells[1][1] != "" || table.Cells[2][2] != "" ||
		table.Cells[2][3] != "[there](https://example.org)" || table.Align[3] != "---:" {
		t.Fatalf("insertion lost data: %#v", table)
	}
	for row, cells := range table.Cells {
		for col, value := range cells {
			offset := table.CellOffset(row, col)
			if i, j := table.CellAt(offset); i != row || j != col {
				t.Fatalf("lookup at %d returned [%d, %d], expected [%d, %d]", offset, i, j, row, col)
			}
			end := table.SourceOffset(row, col, len(value))
			if table.Markdown()[offset:end] != strings.ReplaceAll(value, "|", "\\|") {
				t.Fatalf("offsets mismatched: %q", value)
			}
		}
	}
	if !table.Apply("removeRow", 1, 0, "") || !table.Apply("removeColumn", 0, 2, "") || table.Markdown() != src {
		t.Fatalf("removal corrupted data: %q", table.Markdown())
	}
}

func TestTableGuards(t *testing.T) {
	for _, source := range []string{
		"", "word\n---", "malformed|table\n---|b", "a|b\n--|--\n1|2|hidden",
		"| A | B |\n| --- | --- |\n\nnext", "- A|B\n  -|-", "> A | B\n> ---|---\nnext",
	} {
		if table := ReadTable(source); table != nil {
			t.Errorf("read invalid table %q: %#v", source, table)
		}
	}
	const source = "> | One |\r\n> | :---: |"
	table := ReadTable(source)
	if table == nil || table.Apply("removeRow", 0, 0, "") || table.Apply("removeColumn", 0, 0, "") ||
		table.Apply("addRow", 1, 0, "") || table.Apply("set", -1, 0, "") || table.Apply("unknown", 0, 0, "") || table.Markdown() != source {
		t.Fatalf("invalid edit accepted: %#v", table)
	}
	if !table.Apply("addRow", 0, 0, "") || !table.Apply("set", 1, 0, "`x|y`") ||
		table.Markdown() != source+"\r\n> | `x\\|y` |" || !reflect.DeepEqual(table, ReadTable(table.Markdown())) {
		t.Fatalf("quote or code span failed: %#v", table)
	}
}

func FuzzReadTable(f *testing.F) {
	f.Add("a | b\n--|--\nc | d")
	f.Add("a|b\n-|-\n𠮷\\|a|b")
	f.Add("|  |\n| --- |")
	f.Add("a|b\r\n:--|--:\r\n...")
	f.Fuzz(func(t *testing.T, source string) {
		if !utf8.ValidString(source) {
			return
		}
		table := ReadTable(source)
		if table == nil {
			return
		}
		for r, row := range table.Cells {
			for c, value := range row {
				from := table.Starts[r][c]
				end := table.SourceOffset(r, c, len(value))
				if source[from:end] != strings.ReplaceAll(value, "|", "\\|") {
					t.Fatalf("wrong source mapping %q for cell %q", source[from:end], value)
				}
			}
		}
		if !table.Apply("addColumn", 0, 0, "") || !reflect.DeepEqual(ReadTable(table.Markdown()), table) {
			t.Fatalf("round trip failed for %#v", table)
		}
	})
}

func TestInsertTableKeepsStructuredBlocksIntact(t *testing.T) {
	for _, tc := range []struct {
		source, kind string
		before       bool
	}{
		{"| A | B |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |", "table", false},
		{"~~~mermaid\nflowchart LR\nA-->B\n~~~", "mermaid", false},
		{"```go\r\ncode\r\n```", "code", false},
		{"~~~mermaid\nflowchart LR\nA-->B", "mermaid", true},
		{"~~~~\ncode\n~~~\n", "code", true},
		{"```\n", "code", true},
	} {
		const prefix = "Intro\n\n"
		src := prefix + tc.source
		for _, pos := range []int{len(prefix) + 1, len(prefix) + len(tc.source)/2, len(src)} {
			got := Format(src, pos, pos, "table")
			blocks := Parse(got.Text)
			if len(blocks) != 3 {
				t.Fatalf("insertion at %d broke the block: %q", pos, got.Text)
			}
			original, added := blocks[1], blocks[2]
			if tc.before {
				added, original = original, added
			}
			if original.Kind != tc.kind || !strings.HasPrefix(got.Text[original.Start:], tc.source) ||
				added.Kind != "table" || got.Start != added.Start+2 {
				t.Fatalf("insertion at %d changed the block or caret: %#v", pos, got)
			}
		}
	}
}
