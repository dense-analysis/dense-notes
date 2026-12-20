package markdown

import (
	"strings"
	"testing"
)

func TestPasteInlineBoundaries(t *testing.T) {
	for _, tc := range []struct{ html, want string }{
		{"<b>one </b><strong>two</strong> <em> italic </em>next", "**one two** *italic* next"},
		{"<b>one<br>two</b> <del><i>three</i></del>", "**one**  \n**two** ~~*three*~~"},
		{"<h3>Title<br>part 2 ##</h3>", "### Title part 2 #\\#"},
		{"<blockquote><p>A</p><p>B</p><blockquote>C</blockquote></blockquote><hr>", "> A\n> \n> B\n> \n> > C\n\n* * *"},
		{"<code>ab</code><kbd>cd</kbd> <code>`x`</code>", "`abcd` `` `x` ``"},
		{"<pre><code>  a &lt; b<br>```\n<script>gone</script>x\n</code></pre>", "````\n  a < b\n```\nx\n````"},
		{"<code><pre>line\nend</pre></code>", "```\nline\nend\n```"},
	} {
		if got := Paste("", tc.html); got != tc.want {
			t.Errorf("Paste(%q) = %q, want %q", tc.html, got, tc.want)
		}
	}
}

func TestPasteLiteralText(t *testing.T) {
	const raw = "<p># Title<br>***<br>- [x] fake<br>1. fake<br>&lt;tag&gt; [label](url) " +
		"**literal** ~~old~~ _i_ `name` &amp;amp; 中文</p>"
	const want = "# Title\n***\n- [x] fake\n1. fake\n<tag> [label](url) " +
		"**literal** ~~old~~ _i_ `name` &amp; 中文"
	md := Paste("", raw)
	b := Parse(md)
	if len(b) != 1 || b[0].Kind != "paragraph" || joined(b[0].Runs) != want {
		t.Fatalf("literal text changed: %q, %#v", md, b)
	}
	for _, r := range b[0].Runs {
		if r.Bold || r.Italic || r.Strike || r.Code || r.URL != "" {
			t.Fatalf("literal text became markup: %#v", r)
		}
	}
}

func TestPasteStructuralAttributesOnly(t *testing.T) {
	const raw = `<a href="https://example.org/a (1)?q=x&amp;y=2" onclick="bad">a [label]</a>
		<img src="https://example.org/p.png" alt="A ](link) B" style="bad">
		<a href="mailto:me@example.com">Mail</a>
		<a href="https://secret@example.org">credentials</a>
		<a href="java&#115;cript:alert(1)">unsafe</a>
		<a href="//example.org">relative</a>
		<img src="data:image/png;base64,bad"><input type="password" value="secret">
		<template>bad</template><svg>bad</svg><object>bad</object><textarea>bad</textarea>`
	const want = `[a \[label\]](https://example.org/a%20%281%29?q=x&y=2) ` +
		`![A \](link) B](https://example.org/p.png) [Mail](mailto:me@example.com) credentials unsafe relative`
	if md := Paste("", raw); md != want {
		t.Errorf("got %q, want %q", md, want)
	}
	if md := Paste("fallback", `<script>bad</script><img src="file:///tmp/bad">`); md != "fallback" {
		t.Errorf("lost plain flavor: %q", md)
	}
}

func TestPasteWrappedTasksAndSublists(t *testing.T) {
	const raw = `<ol start="9"><li><label><input type="CHECKBOX" checked></label>
		<div>first</div></li><ul><li><input type="checkbox">second</li></ul>
		<li>third</li></ol><p><input type="checkbox">fourth</p>`
	md := Paste("", raw)
	b := Parse(md)
	if len(b) != 4 || b[0].Marker != "9." || !b[0].Checked || joined(b[0].Runs) != "first" ||
		b[1].Depth != 1 || b[1].Kind != "task" || joined(b[1].Runs) != "second" ||
		b[2].Marker != "10." || joined(b[2].Runs) != "third" ||
		b[3].Kind != "task" || joined(b[3].Runs) != "fourth" {
		t.Fatalf("lost list structure: %q, %#v", md, b)
	}
}

func TestPasteRaggedTable(t *testing.T) {
	const raw = "<table><caption>Title</caption><tr><th align='right'>Count</th><th align='center'>Name</th></tr>" +
		"<tr><td>2</td><td>A|B<br>C</td><td><code>x|y</code></td></tr><tr><td>0</td></tr></table>"
	md := Paste("", raw)
	b := Parse(md)
	if len(b) != 2 || b[0].Kind != "table" || len(b[0].Rows) != 3 || strings.Join(b[0].Align, ",") != "right,center,left" ||
		len(b[0].Rows[1]) != 3 || joined(b[0].Rows[1][1]) != "A|B\nC" ||
		joined(b[0].Rows[1][2]) != "x|y" || !b[0].Rows[1][2][0].Code || joined(b[1].Runs) != "Title" {
		t.Fatalf("lost table structure: %q, %#v", md, b)
	}
	table, _, _ := strings.Cut(md, "\n\n")
	grid := ReadTable(table)
	if grid == nil || !grid.Apply("set", 2, 2, "more") || !strings.Contains(grid.Markdown(), `A\|B<br>C`) {
		t.Fatalf("pasted table cannot be edited: %q", md)
	}
}

func TestPasteInlineWrappers(t *testing.T) {
	for _, tc := range []struct{ html, want string }{
		{`<p>Great!</p>`, "Great!"},
		{`<span>!</span><a href="https://e.com">site</a>`, `\![site](https://e.com)`},
		{`<b>See!</b><strong><a href="https://e.com">site</a></strong>`, `**See\![site](https://e.com)**`},
		{`<b><code>a</code></b><b><code>b</code></b>`, "**`ab`**"},
		{"<i><code>x`</code></i><em><kbd>`y</kbd></em>", "*```x``y```*"},
		{`<span><code>a</code></span> <span><code>b</code></span>`, "`a` `b`"},
		{`<code>a</code><b><code>b</code></b>`, "`a`**`b`**"},
	} {
		if md := Paste("", tc.html); md != tc.want {
			t.Errorf("Paste(%q) = %q, want %q", tc.html, md, tc.want)
		}
	}
}

func TestPasteCodeInsideTable(t *testing.T) {
	const raw = "<table><tr><th>Command</th><th>Effect</th></tr>" +
		"<tr><td><pre><code>echo a|b\n  ls\n</code></pre></td><td>List</td></tr></table>"
	md := Paste("", raw)
	b := Parse(md)
	if len(b) != 1 || b[0].Kind != "table" || len(b[0].Rows) != 2 || joined(b[0].Rows[1][0]) != "echo a|b\n  ls" ||
		!b[0].Rows[1][0][0].Code || joined(b[0].Rows[1][1]) != "List" {
		t.Fatalf("lost table around code: %q, %#v", md, b)
	}
}

func TestPasteStyledChecklists(t *testing.T) {
	const raw = `<ul><li><strong><input type="checkbox" checked>Done</strong></li>
		<li><i><input type="checkbox"></i><span>To do</span></li></ul>`
	if got := Paste("", raw); got != "- [x] **Done**\n- [ ] To do" {
		t.Fatalf("formatting consumed the checkboxes: %q", got)
	}
}
