package markdown

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestListEnter(t *testing.T) {
	for _, test := range []struct{ before, after string }{
		{"- [x] Pack🧳¦", "- [x] Pack🧳\n- [ ] ¦"},
		{"* [X] todo¦ later\n* [ ] another", "* [X] todo\n* [ ] ¦ later\n* [ ] another"},
		{"+ [ ] apples¦", "+ [ ] apples\n+ [ ] ¦"},
		{"- [x]ylophone¦", "- [x]ylophone\n- [ ] ¦"},
		{"- [ ] prepare\n  - [x] nested¦", "- [ ] prepare\n  - [x] nested\n  - [ ] ¦"},
		{"- outer\n    - [x] nested¦", "- outer\n    - [x] nested\n    - [ ] ¦"},
		{"> 9. [x] tea¦", "> 9. [x] tea\n> 10. [ ] ¦"},
		{"1) first¦", "1) first\n2) ¦"},
		{"* a\r\n* b¦", "* a\r\n* b\r\n* ¦"},
		{"- first\n- ¦", "- first\n\n¦"},
		{"- first\n\n- ¦", "- first\n\n¦"},
		{"- [x] done\n- [ ] ¦\nnext", "- [x] done\n\n¦\nnext"},
		{"> - [x] done\n> - [ ] ¦", "> - [x] done\n>\n> ¦"},
		{"- [ ]¦", "- [ ]\n- [ ] ¦"},
		{"> - [ ] ¦", "> - [ ] \n> - [ ] ¦"},
		{"- outer\n  - [X] ¦", "- outer\n  - [X] \n  - [ ] ¦"},
		{"🍃\r\n\r\n1.¦", "🍃\r\n\r\n1. \r\n2. ¦"},
		{"* ¦\n* existing", "* \n* ¦\n* existing"},
		{"Title\n-¦", "Title\n-¦"},
		{"ordinary text¦", "ordinary text¦"},
		{"- [¦ ] write", "- [¦ ] write"},
		{"~~~md\n- [x] code¦\n~~~", "~~~md\n- [x] code¦\n~~~"},
		{"    - [ ] literal¦", "    - [ ] literal¦"},
		{"* * *¦", "* * *¦"},
	} {
		before, rest, _ := strings.Cut(test.before, "¦")
		edit := Format(before+rest, len(before), len(before), "enter")
		actual := edit.Text[:edit.Start] + "¦" + edit.Text[edit.End:]
		if actual != test.after || edit.Start != edit.End {
			t.Errorf("Enter in %q got %q, want %q", test.before, actual, test.after)
		}
	}
	s := "- [x] A omitted B"
	if edit := Format(s, len("- [x] A"), len(s)-1, "enter"); edit.Text != "- [x] A\n- [ ] B" {
		t.Errorf("replace selection = %#v", edit)
	}
	for _, s := range []string{"- [x] done\n- [ ] ", "1. a\n2. ", "* start\r\n- [ ] ", "> - [x] done\n> - [ ] "} {
		edit := Format(s, len(s), len(s), "enter")
		blocks := Parse(edit.Text + "after")
		if len(blocks) != 2 || blocks[1].Kind != "paragraph" && blocks[1].Kind != "quote" || joined(blocks[1].Runs) != "after" {
			t.Errorf("new paragraph after list %q: %#v", edit.Text, blocks)
		}
	}
}

func TestEmptyFirstListEnter(t *testing.T) {
	for _, tc := range []struct{ first, next string }{
		{"-", "- "}, {"- ", "- "}, {"*", "* "}, {"* ", "* "},
		{"+", "+ "}, {"+ ", "+ "}, {"1.", "2. "}, {"1. ", "2. "},
		{"9)", "10) "}, {"9) ", "10) "}, {"- [ ] ", "- [ ] "},
		{"* [x]", "* [ ] "}, {"2. [X] ", "3. [ ] "},
	} {
		first := tc.first
		got := Format(first, len(first), len(first), "enter")
		want := first + "\n" + tc.next
		if got != (Edit{want, len(want), len(want)}) || len(Parse(got.Text)) != 2 {
			t.Errorf("Enter after %q got %+v, want two items %q", first, got, want)
			continue
		}
		exit := Format(got.Text, got.Start, got.End, "enter")
		want = first + "\n\n"
		if exit != (Edit{want, len(want), len(want)}) {
			t.Errorf("second Enter after %q got %+v, want %q", first, exit, want)
		}
		if source := Format(first, len(first), len(first), "sourceEnter"); source != (Edit{}) {
			t.Errorf("source Enter after %q got %+v, want an empty paragraph", first, source)
		}
	}
}

func TestBlockBackspace(t *testing.T) {
	for _, test := range []struct{ before, after string }{
		{"A\n\n¦B", "A\n¦B"},
		{"A\n¦\nB", "A¦\nB"},
		{"A\n \t¦\nB", "A\n ¦\nB"},
		{"A\r\n¦", "A¦"},
		{"# **hé**\n¦**llo**\n\nNext", "# **hé¦llo**\n\nNext"},
		{"## 🌱\n¦Next", "## 🌱¦Next"},
		{"- [x] Task\n- [ ] ¦Next", "- [x] Task\n\n¦Next"},
		{"- First\n- ¦", "- First\n\n¦"},
		{"1. ¦First", "¦First"},
		{"¦First", "¦First"},
		{"Fir¦st", "Fir¦st"},
		{"~~~\n- ¦code\n~~~", "~~~\n- ¦code\n~~~"},
	} {
		before, rest, _ := strings.Cut(test.before, "¦")
		edit := Format(before+rest, len(before), len(before), "backspace")
		actual := edit.Text[:edit.Start] + "¦" + edit.Text[edit.End:]
		if actual != test.after || edit.Start != edit.End {
			t.Errorf("Backspace in %q got %q, want %q", test.before, actual, test.after)
		}
	}
	if got := Format("A\nB", 2, 3, "backspace"); got != (Edit{"A\nB", 2, 3}) {
		t.Errorf("changed a selection: %+v", got)
	}
}

func TestToolbarInline(t *testing.T) {
	for action, marker := range map[string]string{"bold": "**", "italic": "*", "strike": "~~", "code": "`"} {
		source := "🌿 café together"
		left, right := len("🌿 "), len("🌿 café")
		edit := Format(source, left, right, action)
		if edit.Text != "🌿 "+marker+"café"+marker+" together" || edit.Text[edit.Start:edit.End] != "café" {
			t.Fatalf("%s = %#v", action, edit)
		}
		if again := Format(edit.Text, edit.Start, edit.End, action); again != (Edit{source, left, right}) {
			t.Errorf("%s toggle = %#v", action, again)
		}
		caret := Format("", 0, 0, action)
		if caret.Text != marker+marker || caret.Start != len(marker) || caret.End != caret.Start {
			t.Errorf("%s caret = %#v", action, caret)
		}
		if again := Format(caret.Text, caret.Start, caret.End, action); again != (Edit{}) {
			t.Errorf("%s empty toggle = %#v", action, again)
		}
	}
	if edit := Format("**bold**", 2, 6, "italic"); edit.Text != "***bold***" {
		t.Errorf("adding italics corrupted bold: %#v", edit)
	}
	if edit := Format("**bold**", 0, 8, "bold"); edit.Text != "bold" {
		t.Errorf("removing bold: %#v", edit)
	}
	if edit := Format(" `hi`  ", 0, 7, "code"); edit.Text != " `` `hi` ``  " {
		t.Errorf("backticks: %#v", edit)
	}
}

func TestToolbarLines(t *testing.T) {
	for _, test := range []struct{ action, before, after string }{
		{"checklist", "", "- [ ] "},
		{"checklist", "Hi", "- [ ] Hi"},
		{"checklist", "Hi\nThere", "- [ ] Hi\n- [ ] There"},
		{"checklist", "- [x] done\n- [ ] pending", "done\npending"},
		{"checklist", "- [x] done\n- pending\nnew", "- [x] done\n- [ ] pending\n- [ ] new"},
		{"checklist", "> * nested\r\n\r\n## tea", "> - [ ] nested\r\n\r\n- [ ] tea"},
		{"bullet", "- [x] task", "- task"},
		{"bullet", "3. three", "three"},
		{"heading", "## header", "header"},
		{"heading", "tea", "## tea"},
	} {
		edit := Format(test.before, 0, len(test.before), test.action)
		if edit.Text != test.after || edit.End != len(edit.Text) {
			t.Errorf("%s(%q) = %#v, want %q", test.action, test.before, edit, test.after)
		}
	}
	edit := Format("🗒 first\nsecond", 0, len("🗒 first\n"), "checklist")
	if edit.Text != "- [ ] 🗒 first\nsecond" || edit.End != len("- [ ] 🗒 first\n") {
		t.Errorf("trailing newline: %#v", edit)
	}
	source := "- [ ] a\n- [x] b\n- [ ] c"
	middle := strings.Index(source, "b")
	edit = Format(source, middle, middle+1, "checklist")
	b := Parse(edit.Text)
	if len(b) != 3 || b[1].Kind != "paragraph" || edit.Text[edit.Start:edit.End] != "b" {
		t.Errorf("removing a marker in the middle of a list: %#v", edit)
	}
}

func FuzzFormatOffsets(f *testing.F) {
	f.Add("- [x] done\n- [ ] two", 2, 12)
	f.Add("🙂\r\n~~café~~", 4, 11)
	f.Add("   ", -5, -1)
	f.Add("", 0, 0)
	f.Fuzz(func(t *testing.T, s string, start, end int) {
		if !utf8.ValidString(s) {
			return
		}
		for _, action := range []string{"checklist", "bullet", "heading", "bold", "italic", "strike", "code", "table", "enter", "backspace"} {
			edit := Format(s, start, end, action)
			if !utf8.ValidString(edit.Text) || !utf8.ValidString(edit.Text[:edit.Start]) || !utf8.ValidString(edit.Text[edit.Start:edit.End]) {
				t.Fatalf("%s returned invalid edit %#v", action, edit)
			}
		}
	})
}

func TestRetypeHeading(t *testing.T) {
	for _, tc := range []struct {
		input, want string
		caret       int
	}{
		{"## # ¦**Trip** _today_", "# **Trip** _today_", 2},
		{"# ###### ¦Trip #2", "###### Trip #2", 7},
		{"   #####\t### ¦Café 🍵\r\nNext", "   ###\tCafé 🍵\r\nNext", 7},
		{"##  ## ¦Title  ##", "##  Title  ##", 4},
		{"### # ¦", "# ", 2},
		{"## #### ¦\nMore", "#### \nMore", 5},
	} {
		left, right, _ := strings.Cut(tc.input, "¦")
		got := RetypeHeading(left+right, len(left))
		if got.Text != tc.want || got.Start != tc.caret || got.End != tc.caret {
			t.Errorf("retyping %q returned %+v", tc.input, got)
		}
	}
	for _, input := range []string{"## #¦Title", "# #tag ¦", "# old # ¦Title", "### ¦Title",
		"# ####### ¦Title", "- [ ] # ¦Task", "> # ## ¦Quote", "    # ## ¦code",
		"\t# ## ¦code", "Title\n## ¦", "# **## ¦Title**", "### ##\t¦Title"} {
		left, right, _ := strings.Cut(input, "¦")
		if edit := RetypeHeading(left+right, len(left)); edit != (Edit{Text: left + right}) {
			t.Errorf("changed %q to %+v", input, edit)
		}
	}
	for _, caret := range []int{-1, 0, 500} {
		if edit := RetypeHeading("# # ", caret); edit != (Edit{Text: "# # "}) {
			t.Errorf("accepted invalid caret %d", caret)
		}
	}
}

func TestOpenCodeFence(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"```¦", "```\n¦\n```"},
		{"~~~¦", "~~~\n¦\n~~~"},
		{"```python¦", "```python\n¦\n```"},
		{"~~~typescript¦\nFollowing", "~~~typescript\n¦\n~~~\nFollowing"},
		{"Before\r\n```` c++ title=hello¦\r\nNext", "Before\r\n```` c++ title=hello\r\n¦\r\n````\r\nNext"},
		{"  ~~~~text¦", "  ~~~~text\n  ¦\n  ~~~~"},
		{"> ```mermaid¦", "> ```mermaid\n> ¦\n> ```"},
		{"- ~~~sh¦", "- ~~~sh\n  ¦\n  ~~~"},
		{"~~~go¦\n~~~", "~~~go\n¦\n~~~"},
		{"~~~go¦\nx\n~~~\n~~~py\ny\n~~~", "~~~go\n¦\nx\n~~~\n~~~py\ny\n~~~"},
		{"```¦\n```\n\n```\ny\n```", "```\n¦\n```\n\n```\ny\n```"},
		{"~~~ts¦\nNext\n~~~py\nx\n~~~", "~~~ts\n¦\n~~~\nNext\n~~~py\nx\n~~~"},
		{"```¦\nNext\n```\nx\n```", "```\n¦\n```\nNext\n```\nx\n```"},
		{"```go¦\nNext\n```mermaid\ngraph LR\n```", "```go\n¦\n```\nNext\n```mermaid\ngraph LR\n```"},
		{"```go¦\ntext\n````  \nAfter", "```go\n¦\ntext\n````  \nAfter"},
		{"~~~js¦\n```", "~~~js\n¦\n~~~\n```"},
		{"~~~js¦\n", "~~~js\n¦\n~~~\n"},
		{"```go\n~~~json¦\n```", "```go\n~~~json¦\n```"},
		{"```go\nx\n```¦", "```go\nx\n```¦"},
		{"```py¦thon", "```py¦thon"},
		{"```a`b¦", "```a`b¦"},
		{"text ~~~¦", "text ~~~¦"},
		{"~~¦", "~~¦"},
		{"    ```¦", "    ```¦"},
	} {
		before, after, _ := strings.Cut(tc.before, "¦")
		edit := Format(before+after, len(before), len(before), "enter")
		got := edit.Text[:edit.Start] + "¦" + edit.Text[edit.End:]
		if got != tc.after || edit.Start != edit.End {
			t.Errorf("Enter at %q produced %q, want %q", tc.before, got, tc.after)
		}
	}
}
