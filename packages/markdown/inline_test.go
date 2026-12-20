package markdown

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestInlineStyles(t *testing.T) {
	for _, tc := range []struct{ source, visible, styles string }{
		{"**bold**", "bold", "B"},
		{"__bold__", "bold", "B"},
		{"*italic*", "italic", "I"},
		{"_italic_", "italic", "I"},
		{"~~old~~", "old", "S"},
		{"***both***", "both", "BI"},
		{"**_mixed_**", "mixed", "BI"},
		{"~~**old**~~", "old", "BS"},
		{"`**code**`", "**code**", "C"},
		{"`` `a|b` ``", "`a|b`", "C"},
		{"**a\nb**", "a\nb", "B"},
		{"**[page](https://x)**", "[page](https://x)", "B"},
		{"unfinished **", "unfinished **", ""},
		{"\\*escaped\\*", "\\*escaped\\*", ""},
		{"~~~mermaid\n**x**\n~~~", "~~~mermaid\n**x**\n~~~", ""},
		{"    **example**", "    **example**", ""},
	} {
		r := Inline(tc.source)
		if r.Text != tc.visible || len(r.Runs) != 1 {
			t.Fatalf("render %q = %#v", tc.source, r)
		}
		style := r.Runs[0]
		if style.Bold != strings.Contains(tc.styles, "B") || style.Italic != strings.Contains(tc.styles, "I") ||
			style.Strike != strings.Contains(tc.styles, "S") || style.Code != strings.Contains(tc.styles, "C") {
			t.Errorf("style %q: %#v", tc.source, style)
		}
	}
	r := Inline("🧐 **bold _both_** and ~~old~~")
	if len(r.Runs) != 5 || r.Runs[2].Start != len("🧐 bold ") || !r.Runs[2].Italic || !r.Runs[2].Bold ||
		r.Runs[3].Italic || !r.Runs[4].Strike || joined(r.Runs) != r.Text {
		t.Fatal(r.Runs)
	}
}

func TestInlineReplace(t *testing.T) {
	for _, tc := range []struct{ src, value, want string }{
		{"left **a🙂b** end", "left a🙂x¦b end", "left **a🙂xb** end"},
		{"_old_", "new¦", "_new_"},
		{"_foo_", "foo!¦", "_foo_!"},
		{"_foo_", "fooy¦", "*foo*y"},
		{"__foo__", "y¦foo", "y**foo**"},
		{"**xyz**", "¦", ""},
		{"a **bold** b", "a ¦ b", "a  b"},
		{"a **bold** b", "a bo¦b", "a **bo**b"},
		{"**bold** and *italic*", "bo+¦lic", "**bo**+*lic*"},
		{"**the quick** brown", "the ¦ brown", "**the**  brown"},
		{"**x` `y**", "¦ y", "**` `y**"},
		{"**x` `y**", "x ¦", "**x` `**"},
		{"[**label**](https://x)", "[lab¦](https://x)", "[**lab**](https://x)"},
		{"**one**", "one **two**¦", "**one** **two**"},
	} {
		pre, post, _ := strings.Cut(tc.value, "¦")
		edit := Inline(tc.src).Replace(pre+post, len(pre))
		if edit.Text != tc.want || edit.Start != edit.End || Inline(edit.Text).VisibleOffset(edit.Start) > len(pre) {
			t.Errorf("replace %q → %q got %#v want %q", tc.src, tc.value, edit, tc.want)
		}
	}
}

func TestLiveFormatting(t *testing.T) {
	for _, tc := range []struct{ typed, visible string }{
		{"*foo* **bar** _baz_ ~~done~~", "foo bar baz done"},
		{"**bold** and `code`", "bold and code"},
		{"_foo_y", "fooy"},
		{"*foo*bar", "foobar"},
		{"***both*** then **more**", "both then more"},
	} {
		r := Inline("")
		cursor := 0
		for _, ch := range tc.typed {
			next := r.Text[:cursor] + string(ch) + r.Text[cursor:]
			replace := r.Replace
			if ch == '*' {
				replace = r.TypeStar
			}
			edit := replace(next, cursor+utf8.RuneLen(ch))
			r = Inline(edit.Text)
			cursor = r.VisibleOffset(edit.Start)
		}
		if r.Text != tc.visible || cursor != len(r.Text) {
			t.Errorf("typing %q yielded %q source %q cursor %d", tc.typed, r.Text, r.source, cursor)
		}
		for r.Text != "" {
			_, n := utf8.DecodeLastRuneInString(r.Text)
			pos := len(r.Text) - n
			edit := r.Replace(r.Text[:pos], pos)
			if len(edit.Text) >= len(r.source) {
				t.Fatalf("backspace stuck at %q", r.source)
			}
			r = Inline(edit.Text)
		}
		if r.source != "" {
			t.Fatalf("left markers in source %q", r.source)
		}
	}
}

func TestTypedStar(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"*word¦", "**word**¦"},
		{"_one_ *two words¦ after", "_one_ **two words**¦ after"},
		{"*Café 🍵¦!", "**Café 🍵**¦!"},
		{"¦finally*", "**¦finally**"},
		{"* _first_ and *next¦", "* _first_ and **next**¦"},
		{"*old* then *new¦", "*old* then **new**¦"},
		{"*outer _inner_¦", "**outer _inner_**¦"},
		{"**bold¦", "**bold*¦"},
		{"**bold*¦", "**bold**¦"},
		{"***both**¦", "***both***¦"},
		{"\\*escaped¦", "\\*escaped*¦"},
		{"one `*literal¦", "one `*literal*¦"},
		{"one `code` *next¦", "one `code` **next**¦"},
		{"\\` *next¦", "\\` **next**¦"},
		{"* item¦", "* item*¦"},
		{"*a ¦", "*a *¦"},
		{"*a¦ b", "**a**¦ b"},
		{"[link](https://example.org/*one¦)", "[link](https://example.org/*one*¦)"},
	} {
		a, b, _ := strings.Cut(tc.before, "¦")
		r := Inline(a + b)
		p := r.VisibleOffset(len(a))
		edit := r.TypeStar(r.Text[:p]+"*"+r.Text[p:], p+1)
		if got := edit.Text[:edit.Start] + "¦" + edit.Text[edit.End:]; got != tc.after || edit.Start != edit.End {
			t.Errorf("asterisk at %q produced %q, want %q", tc.before, got, tc.after)
		}
	}
}

func FuzzInline(f *testing.F) {
	f.Add("**x` `y**", " y", 0)
	f.Add("hello ***x***!", "hello y", 7)
	f.Add("**_hello_** \n ~~~", "hello", 2)
	f.Add("**a***b*", "abc", 2)
	f.Add("`\n`", "`", 0)
	f.Fuzz(func(t *testing.T, s, value string, caret int) {
		if !utf8.ValidString(s) || !utf8.ValidString(value) || len(s)+len(value) > 4096 {
			return
		}
		r := Inline(s)
		if !utf8.ValidString(r.Text) || joined(r.Runs) != r.Text {
			t.Fatal("invalid projection", r)
		}
		pos := clampOffset(r.Text, caret)
		if r.VisibleOffset(r.SourceOffset(pos)) != pos || r.Replace(r.Text, pos).Text != s {
			t.Fatal("mapping failed", r)
		}
		edit := r.Replace(value, caret)
		if edit.Start < 0 || edit.Start > len(edit.Text) || !utf8.ValidString(edit.Text) || !utf8.ValidString(edit.Text[:edit.Start]) {
			t.Fatal("invalid edit", edit)
		}
		if next := Inline(edit.Text); !utf8.ValidString(next.Text) {
			t.Fatal("invalid replacement", next)
		}
		star := r.TypeStar(r.Text[:pos]+"*"+r.Text[pos:], pos+1)
		if star.Start != star.End || star.Start < 1 || star.Start > len(star.Text) ||
			!utf8.ValidString(star.Text[:star.Start]) || !utf8.ValidString(star.Text[star.Start:]) {
			t.Fatal("invalid typed asterisk", star)
		}
	})
}

func TestInlineHeadingAndList(t *testing.T) {
	for _, tc := range []struct {
		source        string
		prefix, level int
	}{
		{"## **hello**", 3, 2},
		{"# ", 2, 1},
		{"#tag", 0, 0},
		{"**hello**", 0, 0},
		{"- [x] done", 6, 0},
		{"10. **list**", 4, 0},
		{"    # code", 0, 0},
	} {
		r := Inline(tc.source)
		if r.Prefix != tc.prefix || r.Level != tc.level {
			t.Fatalf("%q: %#v", tc.source, r)
		}
	}
	for _, tc := range []struct{ source, want string }{
		{"# **be¦fore**", "# **be**\n¦**fore**"},
		{"## Intro¦", "## Intro\n¦"},
		{"~~~mermaid\n# Literal¦\n~~~", "~~~mermaid\n# Literal¦\n~~~"},
		{"- [x] **be¦fore**", "- [x] **be**\n- [ ] ¦**fore**"},
		{"- [x] **be¦ fore**", "- [x] **be**\n- [ ] ¦ **fore**"},
		{"* a _**be¦fore**_ b", "* a _**be**_\n* ¦_**fore**_ b"},
		{"1. `ca¦fé`", "1. `ca`\n2. ¦`fé`"},
	} {
		before, after, _ := strings.Cut(tc.source, "¦")
		edit := Format(before+after, len(before), len(before), "enter")
		actual := edit.Text[:edit.Start] + "¦" + edit.Text[edit.End:]
		if actual != tc.want {
			t.Errorf("split %q: %q, want %q", tc.source, actual, tc.want)
		}
	}
}

func TestInlineBreak(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"First¦\nNext", "First\n¦\nNext"},
		{"**one¦two**", "**one**\n¦**two**"},
		{"_first_¦\r\n**second**", "_first_\r\n¦\r\n**second**"},
		{"_left¦right_", "_left_\n¦_right_"},
		{"_one_\n¦**two**", "_one_\n\n¦**two**"},
		{"**a _b¦c_ d**", "**a _b_**\n¦**_c_ d**"},
		{"~~ab¦cd~~", "~~ab~~\n¦~~cd~~"},
		{"`hé¦😀`", "`hé`\n¦`😀`"},
		{"~~one~~\n\n¦two", "~~one~~\n\n\n¦two"},
	} {
		pre, post, _ := strings.Cut(tc.before, "¦")
		edit := InlineBreak(pre+post, len(pre), len(pre))
		if actual := edit.Text[:edit.Start] + "¦" + edit.Text[edit.End:]; actual != tc.after {
			t.Errorf("%q returned %q, want %q", tc.before, actual, tc.after)
		}
	}
	input := "one\n**two**\nthree"
	if got := joined(Parse(input)[0].Runs); got != "one\ntwo\nthree" {
		t.Fatalf("collapsed deliberate line breaks: %q", got)
	}
}

func TestRejoinInlineBreak(t *testing.T) {
	for _, source := range []string{"**héllo**", "_héllo_", "~~héllo~~", "`héllo`", "**_héllo_**", "***héllo***", "prefix **héllo** end"} {
		pos := strings.Index(source, "l")
		split := InlineBreak(source, pos, pos)
		field := Inline(split.Text)
		cursor := field.VisibleOffset(split.End)
		joined := field.Replace(field.Text[:cursor-1]+field.Text[cursor:], cursor-1)
		if joined.Text != source || joined.Start != pos || joined.End != pos {
			t.Errorf("rejoining %q produced %+v, expected %q at %d", split.Text, joined, source, pos)
		}
	}
}

func TestRejoinDifferentStylesAndSelections(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"**_Left_**\n**Right** tail", "***Left*Right** tail"},
		{"**Left**\n**_Right_** tail", "**Left*Right*** tail"},
		{"**Left**\n__Right__ tail", "**LeftRight** tail"},
		{"_Left_ **removed** _Right_ tail", "_LeftRight_ tail"},
		{"**_Left_** ~~removed~~ **_Right_** tail", "**_LeftRight_** tail"},
		{"**Left**\n_Right_ tail", "**Left***Right* tail"},
	} {
		field := Inline(tc.source)
		pos := len("Left")
		value := field.Text[:pos] + field.Text[strings.Index(field.Text, "Right"):]
		edit := field.Replace(value, pos)
		got := Inline(edit.Text)
		if edit.Text != tc.want || got.Text != "LeftRight tail" || got.VisibleOffset(edit.End) != pos {
			t.Errorf("joining %q got %+v (%q), want %q", tc.source, edit, got.Text, tc.want)
		}
	}
}
