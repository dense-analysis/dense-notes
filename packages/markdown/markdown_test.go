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
		{Text: "bold ", Bold: true},
		{Text: "both", Bold: true, Italic: true},
		{Text: "old", Strike: true},
		{Text: "&amp;", Code: true},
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

func TestNestingAfterQuoteAndEmptyMarker(t *testing.T) {
	b := Parse("- > parent\n  - [x] child\n- - [ ] also nested\n- [ ] peer")
	if len(b) != 4 || b[0].Depth != 0 || b[1].Depth != 1 || b[2].Depth != 1 || b[3].Depth != 0 {
		t.Fatalf("indentation lost: %#v", b)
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

func TestPreview(t *testing.T) {
	if got := Plain("# Title\n\n- [x] **Hi** <br/> [label](https://example.org)\n\n<div><font size=10>plain</font></div>"); got != "Title Hi label plain" {
		t.Errorf("preview = %q", got)
	}
	if got := Plain(strings.Repeat("🐦", 3000)); !utf8.ValidString(got) || utf8.RuneCountInString(got) > 160 || !strings.HasSuffix(got, "…") {
		t.Errorf("preview = %q", got)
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
