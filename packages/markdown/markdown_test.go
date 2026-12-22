package markdown

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func joined(runs []Run) string {
	var text strings.Builder
	for _, r := range runs {
		text.WriteString(r.Text)
	}
	return text.String()
}

func TestTaskOffsetsOnlyTargetParsedCheckboxes(t *testing.T) {
	input := "🐦 \x60- [ ] not a task\x60\r\n\r\n" +
		"- [ ] one\r\n  - [X] nested\r\n\r\n" +
		"> 3. [x] quoted\r\n\r\n" +
		"~~~md\r\n- [ ] example\r\n~~~"
	var tasks []Block
	for _, block := range Parse(input) {
		if block.Kind == "task" {
			tasks = append(tasks, block)
		}
	}
	if len(tasks) != 3 || tasks[0].Checked || !tasks[1].Checked || !tasks[2].Checked || tasks[1].Depth != 1 {
		t.Fatalf("tasks = %#v", tasks)
	}
	for i, marker := range []string{"[ ] one", "[X] nested", "[x] quoted"} {
		offset := strings.Index(input, marker) + 1
		if tasks[i].Offset != offset {
			t.Errorf("task %d has offset %d, want %d", i, tasks[i].Offset, offset)
		}
		want := []byte(input)
		if tasks[i].Checked {
			want[offset] = ' '
		} else {
			want[offset] = 'x'
		}
		if got := Toggle(input, tasks[i].Offset); got != string(want) {
			t.Errorf("toggle = %q, want %q", got, want)
		}
	}
	for _, offset := range []int{-1, 0, len(input), 5, len(input) + 1} {
		if Toggle(input, offset) != input {
			t.Error("invalid offset modified source")
		}
	}
}

func TestInlineFormattingAndEscapes(t *testing.T) {
	body := "**bold _both_** ~~old~~ \x60&amp;\x60 &amp; \\*one\\*  \nline"
	p := Parse(body)[0]
	if got, want := joined(p.Runs), "bold both old &amp; & *one*\nline"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	for _, want := range []Run{
		{Start: 2, Text: "bold ", Bold: true},
		{Start: 8, Text: "both", Bold: true, Italic: true},
		{Start: 18, Text: "old", Strike: true},
		{Start: 25, Text: "&amp;", Code: true},
	} {
		if !slices.Contains(p.Runs, want) {
			t.Errorf("missing %#v in %#v", want, p.Runs)
		}
	}
	got := Parse("\x60left\r\nright\x60 \\&amp; &#38; &amp;lt;")[0]
	if joined(got.Runs) != "left right &amp; & &lt;" {
		t.Errorf("inline code or escapes changed: %#v", got.Runs)
	}
}

func TestSourceRanges(t *testing.T) {
	parts := []string{
		"# Édit **here**", "alpha\nsecond line  ", "   * [X] this", "     * [ ] that",
		"> 1. [ ] ✈\n>    next", "A | B\n--- | ---\nC | **D**", "X | Y\n--- | ---",
		"~~~go\nexample\n\n~~~", "~~~\n~~~", "    indented\n    code", "Heading\n===",
		"## ATX", "---", "<div>\nContent\n</div>", "~~~no-end\nhello\n",
	}
	for _, eol := range []string{"\n", "\r\n"} {
		source := eol + strings.ReplaceAll(strings.Join(parts, "\n\n"), "\n", eol)
		blocks := Parse(source)
		if len(blocks) != len(parts) {
			t.Fatalf("%d blocks, want %d: %#v", len(blocks), len(parts), blocks)
		}
		for i, b := range blocks {
			if got := source[b.Start:b.End]; got != strings.ReplaceAll(parts[i], "\n", eol) {
				t.Errorf("%d got %q, want %q", i, got, parts[i])
			}
			for _, run := range b.Runs {
				if run.Start < b.Start || run.Start > b.End {
					t.Errorf("run outside source range: %#v", b)
				}
			}
		}
		if !strings.HasPrefix(source[blocks[5].Rows[1][1][0].Start:], "D**") {
			t.Error("wrong table cell start")
		}
		if !strings.HasPrefix(source[blocks[7].Runs[0].Start:], "example") {
			t.Error("wrong code start")
		}
	}
}

func TestSourceLinks(t *testing.T) {
	const source = "🐸 [page](https://host) <https://other> www.example.com"
	for _, r := range Parse(source)[0].Runs {
		if !strings.HasPrefix(source[r.Start:], r.Text) {
			t.Errorf("wrong run start: %#v", r)
		}
	}
}

func TestChecklistSummary(t *testing.T) {
	for source, want := range map[string]string{
		"": "",
		"[ ] a\n\n~~~\n- [x] b\n~~~\n\n`- [ ] code`": "",
		"1. [ ] one": "0 of 1 checked",
		"- [X] ☑\n  - [ ] waiting\n\n> - [x] done\n\n- [bad] text": "2 of 3 checked",
	} {
		if got := ChecklistSummary(source); got != want {
			t.Errorf("summary of %q = %q, want %q", source, got, want)
		}
	}
}

func TestNestingAfterQuoteAndEmptyMarker(t *testing.T) {
	b := Parse("- > parent\n  - [x] child\n- - [ ] also nested\n- [ ] peer")
	if len(b) != 4 || b[0].Depth != 0 || b[1].Depth != 1 || b[2].Depth != 1 || b[3].Depth != 0 {
		t.Fatalf("indentation lost: %#v", b)
	}
}

func TestEmptyListItemRanges(t *testing.T) {
	for _, tc := range []struct {
		prefix, line, suffix, marker string
		depth                        int
	}{
		{"", "-", "\n- label", "•", 0},
		{"- first\n", "- ", "\n  - sublist", "•", 0},
		{"", "  + ", "\n  + label", "•", 0},
		{"", "> *", "\n> * label", "•", 0},
		{"🌿\r\n\r\n", "9. ", "\r\n10. label", "9.", 0},
		{"9) label\n", "1)", "", "10)", 0},
		{"- outer\n\n", "  - ", "", "•", 1},
	} {
		source := tc.prefix + tc.line + tc.suffix
		blocks := Parse(source)
		i := slices.IndexFunc(blocks, func(b Block) bool { return b.Start == len(tc.prefix) })
		if i < 0 {
			t.Errorf("missing marker for %q in %+v", source, blocks)
			continue
		}
		b := blocks[i]
		if b.Kind != "item" || b.Marker != tc.marker || b.Depth != tc.depth ||
			b.Prefix != len(tc.line) || b.End != b.Start+b.Prefix || len(b.Runs) != 0 {
			t.Errorf("empty item in %q got %+v", source, b)
		}
	}
}

func TestTableAndAlignment(t *testing.T) {
	b := Parse("A|B|C\n---|:---:|---:\n**x**|y\\|z|~~0~~")[0]
	if b.Kind != "table" || !slices.Equal(b.Align, []string{"left", "center", "right"}) || len(b.Rows) != 2 {
		t.Fatalf("table = %#v", b)
	}
	if joined(b.Rows[0][2]) != "C" || !b.Rows[1][0][0].Bold || joined(b.Rows[1][1]) != "y|z" || !b.Rows[1][2][0].Strike {
		t.Fatalf("cells = %#v", b.Rows)
	}
}

func TestLinkTargets(t *testing.T) {
	src := "https://example.org/a, www.example.org and me@example.org [ref][1] ![map](https://img.test/map)" +
		" [private](file:///tmp/notes) [data](data:text/plain,content) [unsafe](custom:action)\n\n[1]: https://example.org?a=1&amp;b=2"
	got := map[string]string{}
	for _, r := range Parse(src)[0].Runs {
		if r.URL != "" {
			got[r.Text] = r.URL
		}
	}
	want := map[string]string{
		"https://example.org/a": "https://example.org/a",
		"www.example.org":       "http://www.example.org",
		"me@example.org":        "mailto:me@example.org",
		"ref":                   "https://example.org?a=1&b=2",
		"map":                   "https://img.test/map",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("targets = %#v, want %#v", got, want)
	}
}

func TestBlocksAndFootnotes(t *testing.T) {
	b := Parse("## Notes\n\n> One[^a]\n\n4. list\n5. next\n\n~~~\n# code\n~~~\n\n[^a]: detail")
	var kinds []string
	for _, block := range b {
		kinds = append(kinds, block.Kind)
	}
	if !slices.Equal(kinds, []string{"heading", "quote", "item", "item", "code", "rule", "item"}) ||
		b[0].Level != 2 || joined(b[1].Runs) != "One[1]" || b[2].Marker != "4." || b[3].Marker != "5." ||
		joined(b[4].Runs) != "# code" || b[6].Marker != "[1]" || joined(b[6].Runs) != "detail" {
		t.Fatalf("blocks = %#v", b)
	}
}

func TestPlainSummary(t *testing.T) {
	if got := Plain("# Title\n\n- [x] **Hi** <br/> [label](https://example.org)\n\n<div><font size=10>plain</font></div>"); got != "Title Hi label plain" {
		t.Errorf("summary = %q", got)
	}
	if got := Plain(strings.Repeat("🐦", 3000)); !utf8.ValidString(got) || utf8.RuneCountInString(got) > 160 || !strings.HasSuffix(got, "…") {
		t.Errorf("summary = %q", got)
	}
	if got := Parse(""); got == nil || len(got) != 0 {
		t.Error("empty note should produce an empty array")
	}
}

func TestPastePreservesPlainMarkdown(t *testing.T) {
	for _, input := range []string{"  * x\n\n- [x] yes", "~~~\n<table>literal</table>\n~~~", "<https://example.org>", "<i@example.org>", "a < b > c", "<a@b.example>"} {
		if got := Paste(input, ""); got != input {
			t.Errorf("paste = %q, want %q", got, input)
		}
	}
	source := "# Title\n- [ ] task\n**bold**"
	if got := Paste(source, `<div style="font-family:Serif"># Title<br><span>- [ ] task</span><br>**bold**</div>`); got != source {
		t.Errorf("styled clipboard flavor changed source to %q", got)
	}
}

func TestPasteDiscardsPresentationAndKeepsStructure(t *testing.T) {
	raw := `<style>body{color:red}</style><h2 style="color:red">Notes</h2>
		<p><font face="Serif" color="red"><span style="font-size:80px;color:red">Hi</span></font>
		<strong>Bold</strong> <del>old</del> <a href="https://example.org">link</a> <a href="data:test">plain</a></p>
		<script>unwanted</script><input type="text" value="secret"><iframe>secret</iframe>`
	want := "## Notes\n\nHi **Bold** ~~old~~ [link](https://example.org) plain"
	for _, got := range []string{Paste("alternative", raw), Paste(raw, ""), Paste("alternative", "Version:0.9\r\n<!--StartFragment-->"+raw+"<!--EndFragment-->")} {
		if got != want {
			t.Errorf("paste = %q, want %q", got, want)
		}
	}
	const hidden = "<style>hidden</style><script>ignored</script>"
	if got := Paste(hidden, hidden); got != "" {
		t.Fatalf("paste retained hidden content: %q", got)
	}
}

func TestPasteTablesAndTasks(t *testing.T) {
	got := Paste("", `<ul><li><input type="checkbox" checked disabled> Done</li>
		<li><input type="checkbox">Not yet</li></ul>
		<table><tr><th>Name</th><th>Count</th></tr><tr><td><em>A|B</em></td><td>2</td></tr></table>`)
	b := Parse(got)
	if !strings.HasPrefix(got, "- [x] Done\n- [ ] Not yet\n") {
		t.Errorf("task source = %q", got)
	}
	if len(b) != 3 || b[0].Kind != "task" || !b[0].Checked || joined(b[0].Runs) != "Done" ||
		b[1].Kind != "task" || b[1].Checked || joined(b[1].Runs) != "Not yet" ||
		b[2].Kind != "table" || len(b[2].Rows) != 2 || joined(b[2].Rows[1][0]) != "A|B" {
		t.Fatalf("paste = %q, blocks = %#v", got, b)
	}
}

func TestPasteMixedNestedLists(t *testing.T) {
	html := `<ol start="3"><li>Third
		<ul><li><input type="checkbox" disabled>
			<p>Label with <strong>emphasis</strong></p>
			<ul><li><input type="checkbox" checked>Done</li></ul>
		</li></ul>
	</li><li>Fourth</li></ol>`
	source := Paste("", html)
	b := Parse(source)
	if len(b) != 4 || b[0].Marker != "3." || b[3].Marker != "4." || b[3].Depth != 0 ||
		b[1].Depth != 1 || b[1].Kind != "task" || b[1].Checked || joined(b[1].Runs) != "Label with emphasis" ||
		b[2].Depth != 2 || b[2].Kind != "task" || !b[2].Checked || joined(b[2].Runs) != "Done" {
		t.Fatalf("unexpected nested list: %q, %#v", source, b)
	}
	if got := Toggle(source, b[2].Offset); got != strings.Replace(source, "[x] Done", "[ ] Done", 1) {
		t.Errorf("nested task changed surrounding source: %q", got)
	}
}

func FuzzSourceRanges(f *testing.F) {
	for _, s := range []string{
		"## Header\n\n- [x] hi\n\n    - [ ] there",
		"> ~~~\n>  a\n> ~~~",
		"<div>\nText\n</div>",
		"Heading\n===\n\n|a|b|\n|---|---|\n| | |",
		"🐸 [page](https://host) <https://other> www.example.com",
		"\t \r\n * [ ]\t\n\n~~~\n",
		"Text[^ref]\n\n[^ref]: hi",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, source string) {
		for _, b := range Parse(source) {
			if b.Start < 0 || b.Start > b.End || b.End > len(source) {
				t.Fatalf("invalid source range in %#v", b)
			}
			if b.Kind == "task" && (b.Offset < b.Start || b.Offset >= b.End) {
				t.Fatalf("invalid task in %#v", b)
			}
			check := func(runs []Run) {
				for _, r := range runs {
					if r.Start < b.Start || r.Start > b.End {
						t.Fatalf("run outside block in %#v", b)
					}
				}
			}
			check(b.Runs)
			for _, row := range b.Rows {
				for _, cell := range row {
					check(cell)
				}
			}
		}
	})
}

func TestCaretInsideUnfinishedFence(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		for _, fence := range []string{"~~~", "```"} {
			for _, kind := range []string{"go", "mermaid"} {
				start := fence + kind + nl
				partial := start + "_literal_" + nl
				for _, s := range []string{start, partial, partial + nl} {
					if blocks := Parse(s); len(blocks) != 1 || blocks[0].End != len(s) {
						t.Fatalf("caret after %q left its code block: %#v", s, blocks)
					}
				}
				closed := partial + fence
				if blocks := Parse(closed + nl); len(blocks) != 1 || blocks[0].End != len(closed) {
					t.Fatalf("caret after %q still inside code: %#v", closed, blocks)
				}
			}
		}
	}
}

func TestImageOnAdjacentLine(t *testing.T) {
	const path = "images/4978f372-65ec-4cc4-8823-f87c7ebacd20.png"
	const image = "![Lake](" + path + " \"width=65%\")"
	for _, tc := range []struct {
		before, kind, after string
	}{
		{"**Caption**\n", "paragraph", "More"},
		{"- [x] **Check**\r\n", "task", ""},
		{"- [ ] \n", "task", ""},
		{"- Item\n", "item", "After"},
		{"", "", "Caption"},
	} {
		src := tc.before + image
		if tc.after != "" {
			src += "\n" + tc.after
		}
		blocks := Parse(src)
		if tc.before != "" {
			if len(blocks) < 2 || blocks[0].Kind != tc.kind || blocks[0].End != len(strings.TrimRight(tc.before, "\r\n")) || strings.HasSuffix(joined(blocks[0].Runs), "\n") {
				t.Fatalf("previous line changed: %q %+v", src, blocks)
			}
			blocks = blocks[1:]
		}
		if len(blocks) == 0 || blocks[0].Kind != "image" || blocks[0].Image != path || blocks[0].Width != 65 || src[blocks[0].Start:blocks[0].End] != image {
			t.Fatalf("lost standalone image: %q %+v", src, blocks)
		}
		if tc.after != "" && (len(blocks) != 2 || blocks[1].Kind != "paragraph" || joined(blocks[1].Runs) != tc.after || src[blocks[1].Start:blocks[1].End] != tc.after) {
			t.Fatalf("following line changed: %q %+v", src, blocks)
		}
	}
	if b := Parse(image + "\n" + image); len(b) != 2 || b[0].Kind != "image" || b[1].Kind != "image" {
		t.Fatal("adjacent images", b)
	}
	for _, src := range []string{"- [ ] " + image, "Caption " + image, image + " text\nmore"} {
		if b := Parse(src); len(b) != 1 || b[0].Kind == "image" {
			t.Fatalf("split inline text %q: %+v", src, b)
		}
	}
}
