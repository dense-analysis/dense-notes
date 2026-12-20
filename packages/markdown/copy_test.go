package markdown

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
)

func TestInlineSelectionPreservesPartialFormatting(t *testing.T) {
	for _, tc := range []struct{ source, selection, want string }{
		{"_green forest_", "reen", "_reen_"},
		{"before **first _second_ third** after", "st second th", "**st _second_ th**"},
		{"**first _second_ third**", "econ", "**_econ_**"},
		{"before ~~old~~ and `new`", "ld and ne", "~~ld~~ and `ne`"},
		{"**one two** three", " two th", " **two** th"},
		{"plain **bold** end", "plain ", "plain "},
		{"猫 **🍃 café**", "🍃", "**🍃**"},
		{"**a _b_ c**", "a b c", "**a _b_ c**"},
	} {
		r := Inline(tc.source)
		start := strings.Index(r.Text, tc.selection)
		end := start + len(tc.selection)
		got := InlineSelection(tc.source, end, start)
		if got != tc.want || Inline(got).Text != tc.selection || r.Selection(start, start) != "" {
			t.Errorf("selection %q in %q produced %q, want %q", tc.selection, tc.source, got, tc.want)
		}
	}
	const repeated = "**same** _same_ ~~same~~"
	if got := InlineSelection(repeated, 5, 9); got != "_same_" {
		t.Fatal("copied the wrong occurrence", got)
	}
}

func TestCopyHTMLFormattingAndPaste(t *testing.T) {
	source := "## heading\n\n- [x] **Bold**\n- [ ] _italic_\n\n| A | B |\n|---|---|\n| hello<br>world | ~~no~~ |\n\n> `A < B`\n\nnext\nline"
	html := CopyHTML(source)
	for _, part := range []string{"<h2>heading</h2>", "<ul>", `type="checkbox"`, `checked=""`, "<strong>Bold</strong>", "<em>italic</em>", "<table>", "<th>A</th>", "<td>hello<br>world</td>", "<del>no</del>", "<blockquote>", "<code>A &lt; B</code>", "next<br>"} {
		if !strings.Contains(html, part) {
			t.Errorf("missing %q in %q", part, html)
		}
	}
	pasted := Paste("", html)
	if ChecklistSummary(pasted) != "1 of 2 checked" || !strings.Contains(pasted, "**Bold**") || !strings.Contains(pasted, "~~no~~") || Parse(pasted)[3].Kind != "table" {
		t.Fatalf("formatted clipboard round trip lost structure: %q", pasted)
	}
}

func TestCopyHTMLRestrictsMarkupAndLinks(t *testing.T) {
	source := `[https](https://example.org/?a=1&b=2) <test@example.org> [local](file:///tmp/local) [bad](javascript:alert) <tel:1234>

![sun](` + testImage + `) ![sea](https://private.example/image.png) ![cloud](data:image/png;base64,xyz)
<br onclick="bad"> <img src="private" onerror="bad">

<script>unwanted()</script>

<div onclick="bad">Readable &amp; visible</div>`
	html := CopyHTML(source)
	for _, safe := range []string{`href="https://example.org/?a=1&amp;b=2"`, `href="mailto:test@example.org"`, "local", "sun sea cloud", "Readable &amp; visible"} {
		if !strings.Contains(html, safe) {
			t.Errorf("lost %q in %q", safe, html)
		}
	}
	for _, unsafe := range []string{"file:", "javascript:", `href="tel:`, "<script", "unwanted", "<img", "private", "data:", testImage, "onclick", "onerror"} {
		if strings.Contains(html, unsafe) {
			t.Errorf("copied %q in %q", unsafe, html)
		}
	}
}

func TestCopyFormattedMermaid(t *testing.T) {
	const block = "~~~Mermaid\r\nflowchart LR\r\nA[Start] --> B[Done]\r\n~~~"
	fragment, data := CopyFormatted(block)
	if len(data) == 0 || !bytes.Equal(data, CopyPNG(block)) || fragment != DiagramHTML(data) {
		t.Fatal("diagram did not offer a standalone PNG and matching HTML")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal("diagram produced an invalid bitmap", err)
	}
	if !strings.Contains(fragment, `src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(data)+`"`) || strings.Contains(fragment, "flowchart") {
		t.Fatal("HTML exposed diagram source or failed to include the picture")
	}
	source := "**Before**\n\n" + block + "\n\n_after_\n\n" + block
	mixed, single := CopyFormatted(source)
	if single != nil || CopyPNG(source) != nil || strings.Count(mixed, fragment) != 2 || !strings.Contains(mixed, "<strong>Before</strong>") || !strings.Contains(mixed, "<em>after</em>") {
		t.Fatal("mixed selection dropped text or drawings")
	}
	for _, text := range []string{"~~~mermaid\ninvalid <x>\n~~~", "~~~text\nflowchart LR\nA-->B\n~~~"} {
		html, image := CopyFormatted(text)
		if image != nil || !strings.Contains(html, "<pre><code>") || strings.Contains(html, "<x>") || strings.Contains(html, "<img") {
			t.Fatalf("expected escaped code, got %q", html)
		}
	}
}
