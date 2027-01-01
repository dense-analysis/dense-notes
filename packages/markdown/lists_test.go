package markdown

import (
	"strings"
	"testing"
)

func TestListLabelPrefixes(t *testing.T) {
	const note = "1. Root\n   1. Child\n      1. **Deep**\n\n- [X]\n- [ ] 🍵"
	blocks := Parse(note)
	labels := []string{"Root", "Child", "**Deep**", "", "🍵"}
	if len(blocks) != len(labels) {
		t.Fatalf("parsed %+v", blocks)
	}
	for i, block := range blocks {
		if got := note[block.Start+block.Prefix : block.End]; got != labels[i] {
			t.Errorf("label %d = %q, want %q", i, got, labels[i])
		}
	}
}

func TestListAt(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"- [x] ¦", "checklist"},
		{"* [X]foo: (ba¦r)!", "checklist"},
		{"1) [x]**done¦.**", "checklist"},
		{"- [x!] ¦ordinary", "bullet"},
		{"1) [ ] T¦ea", "checklist"},
		{"> - [X] Task\n>   cont¦inued", "checklist"},
		{"- [ ] Task\n  1. Subta¦sk", "numbered"},
		{"- first\n- ¦", "bullet"},
		{"9. ¦", "numbered"},
		{"+ ¦one\n+ two", "bullet"},
		{"- one\n¦- two", "bullet"},
		{"- item\n\n¦text", ""},
		{"- item\n¦", ""},
		{"~~~md\n- [x] ¦text\n~~~", ""},
		{"    - [x] ¦code", ""},
		{"| Title |\n| --- |\n| - [x] ¦cell |", ""},
		{"* * ¦*", ""},
	} {
		a, b, _ := strings.Cut(tc.text, "¦")
		if got := ListAt(a+b, len(a)); got != tc.want {
			t.Errorf("ListAt(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestListIndent(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"- first\n- sec¦ond\n- last", "- first\n  - sec¦ond\n- last"},
		{"- first\n* sec¦ond", "- first\n  * sec¦ond"},
		{"- first\n- [x] **T¦ea**\n  + milk", "- first\n  - [x] **T¦ea**\n    + milk"},
		{"+ [ ] 🍵\r\n+ [ ] ¦", "+ [ ] 🍵\r\n  + [ ] ¦"},
		{"1. parent\n2. ¦child", "1. parent\n   1. ¦child"},
		{"10) parent\n11) [X] ¦child\n    - sub", "10) parent\n    1) [X] ¦child\n       - sub"},
		{"1. parent\n   1. child\n2. ¦next", "1. parent\n   1. child\n   2. ¦next"},
		{"> - one\n> - two\n>   co¦ntinued", "> - one\n>   - two\n>     co¦ntinued"},
		{"- one\n  * two\n  * ¦three", "- one\n  * two\n    * ¦three"},
		{"- one\n- ¦two\n  ~~~\n  - ex\n  ~~~", "- one\n  - ¦two\n    ~~~\n    - ex\n    ~~~"},
	} {
		left, right, _ := strings.Cut(tc.before, "¦")
		orig := Edit{left + right, len(left), len(left)}
		left, right, _ = strings.Cut(tc.after, "¦")
		got := Format(orig.Text, orig.Start, orig.End, "indent")
		if got != (Edit{left + right, len(left), len(left)}) {
			t.Errorf("indent %q got %+v, want %q", tc.before, got, tc.after)
			continue
		}
		if out := Format(got.Text, got.Start, got.End, "outdent"); out != orig {
			t.Errorf("outdent %q got %+v, want %q", tc.after, out, tc.before)
		}
	}
}

func TestListIndentSelection(t *testing.T) {
	const before = "- parent\n- [x] one\n  + sub\n- [ ] two\n- three"
	const after = "- parent\n  - [x] one\n    + sub\n  - [ ] two\n- three"
	first, last := strings.Index(before, "one"), strings.Index(before, "- three")
	got := Format(before, first, last, "indent")
	if got != (Edit{after, first + 2, last + 6}) {
		t.Errorf("indent including sublist = %+v", got)
	}
	if out := Format(got.Text, got.Start, got.End, "outdent"); out != (Edit{before, first, last}) {
		t.Errorf("outdent including sublist = %+v", out)
	}
}

func TestListIndentBoundaries(t *testing.T) {
	for _, action := range []string{"indent", "outdent", "clearChecked"} {
		for _, s := range []string{"plain", "- only", "- [ ] first", "~~~\n- [x] code", "    * example"} {
			if got := Format(s, len(s), len(s), action); got != (Edit{s, len(s), len(s)}) {
				t.Errorf("%s(%q) = %+v", action, s, got)
			}
		}
	}
	const empty = "- one\n- "
	got := Format(empty, len(empty), len(empty), "indent")
	if got.Text != "- one\n\n  - " || ListAt(got.Text, got.Start) != "bullet" {
		t.Errorf("indented empty item became a heading or a continuation: %+v", got)
	}
}

func TestListClearChecked(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"- [X] ¦", "¦"},
		{"- [x] ¦A\n- [ ] B", "¦- [ ] B"},
		{"- [ ] A\r\n- [x] B¦", "- [ ] A¦"},
		{"- [x] A\n- [ ] B¦\n- [X] C\n", "- [ ] B¦\n"},
		{"- [x] A\n\n- [x] B\n- [ ] C¦\n- D\n- [x] E", "- [x] A\n\n- [ ] C¦\n- D\n- [x] E"},
		{"- [x] A\n  - [ ] B¦\n  - [x] C\n- [x] D", "- [ ] B¦"},
		{"- [ ] A\n- [x] B\n    - [ ] C¦", "- [ ] A\n- [ ] C¦"},
		{"- [X]A!\n  **more**\n- [ ] B¦", "- [ ] B¦"},
		{"- [ ] A¦\n  - [x] B\n\n  - [x] C", "- [ ] A¦\n\n  - [x] C"},
		{"- [x] A\n  - [x] B\n\n  - [x] C\n  - [ ] D¦", "- [x] A\n  - [x] B\n\n  - [ ] D¦"},
		{"- [ ] A¦\n- [x] B\n  ~~~\n  - [x] code\n  ~~~", "- [ ] A¦\n~~~\n- [x] code\n~~~"},
		{"- [x] A\n  - [x] B\n    - [ ] C¦\n  - [ ] D", "- [ ] C¦\n- [ ] D"},
		{"- [x] A\n  + keep\n- [ ] B¦", "+ keep\n- [ ] B¦"},
		{"> 1. [x] A\n> 2. [ ] ¦🍵", "> 2. [ ] ¦🍵"},
		{"- [ ] ¦A\n- [X] B\ntext", "- [ ] ¦A\ntext"},
		{"- [ ] ¦A\n- [x] B\n\n~~~\n- [x] code\n~~~", "- [ ] ¦A\n\n~~~\n- [x] code\n~~~"},
		{"- [ ] ¦A\n- [x] B\n\n| task |\n| --- |\n| - [x] C |", "- [ ] ¦A\n\n| task |\n| --- |\n| - [x] C |"},
	} {
		left, right, _ := strings.Cut(tc.before, "¦")
		got := Format(left+right, len(left), len(left), "clearChecked")
		left, right, _ = strings.Cut(tc.after, "¦")
		if got != (Edit{left + right, len(left), len(left)}) {
			t.Errorf("clear checked in %q got %+v, want %q", tc.before, got, tc.after)
		}
	}
}

func TestListCheckAll(t *testing.T) {
	for _, tc := range []struct{ before, checked, unchecked string }{
		{
			"- [ ] A\n  - [X] **¦🍵**\n  - [ ]\n- [x] D",
			"- [x] A\n  - [X] **🍵**\n  - [x]\n- [x] D",
			"- [ ] A\n  - [ ] **🍵**\n  - [ ]\n- [ ] D",
		},
		{
			"- [ ] A\n\n- [ ] ¦B\n- [x] C\n- plain\n- [x] D",
			"- [ ] A\n\n- [x] B\n- [x] C\n- plain\n- [x] D",
			"- [ ] A\n\n- [ ] B\n- [ ] C\n- plain\n- [x] D",
		},
		{
			"> 1) [X]A\r\n> 2) [¦ ] ~~B~~ [x]\r\n>\r\n> 3) [ ] C",
			"> 1) [X]A\r\n> 2) [x] ~~B~~ [x]\r\n>\r\n> 3) [ ] C",
			"> 1) [ ]A\r\n> 2) [ ] ~~B~~ [x]\r\n>\r\n> 3) [ ] C",
		},
		{
			"- [ ] ¦A\n  ~~~\n  - [ ] example\n  ~~~\n- [x] B\n\n  - [x] C",
			"- [x] A\n  ~~~\n  - [ ] example\n  ~~~\n- [x] B\n\n  - [x] C",
			"- [ ] A\n  ~~~\n  - [ ] example\n  ~~~\n- [ ] B\n\n  - [x] C",
		},
	} {
		left, right, _ := strings.Cut(tc.before, "¦")
		for action, text := range map[string]string{"checkAll": tc.checked, "uncheckAll": tc.unchecked} {
			want := Edit{text, len(left), len(left + right)}
			for _, source := range []string{left + right, text} {
				if got := Format(source, want.Start, want.End, action); got != want {
					t.Errorf("%s(%q) = %+v, want %+v", action, source, got, want)
				}
			}
		}
	}
}

func TestCheckAllOutsideChecklist(t *testing.T) {
	for _, text := range []string{"- [x] A\n- [ ] B\n- plain", "~~~\n- [x] example", "| task |\n| --- |\n| - [ ] C |"} {
		for _, action := range []string{"checkAll", "uncheckAll"} {
			if got := Format(text, len(text), len(text), action); got != (Edit{text, len(text), len(text)}) {
				t.Errorf("%s outside a checklist changed %q to %+v", action, text, got)
			}
		}
	}
}
