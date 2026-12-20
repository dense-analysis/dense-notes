package mobile

import (
	"strings"
	"testing"

	"dense.notes/packages/markdown"
)

func TestFormattedCopyUTF16(t *testing.T) {
	const source = "🍃 **café 🫖** ~~old~~"
	selected := InlineSelection(source, 10, 5)
	if selected != "**fé 🫖**" || CopyHTML(selected) != "<p><strong>fé 🫖</strong></p>" {
		t.Fatal("lost bold inside a partial UTF-16 selection", selected, CopyHTML(selected))
	}
	if html := CopyHTML("- [x] 🍃\n- [ ] **茶**"); !strings.Contains(html, `type="checkbox"`) || !strings.Contains(html, "<strong>茶</strong>") {
		t.Fatal("formatted selection lost GFM markup", html)
	}
}

func TestMobileDiagramCopy(t *testing.T) {
	const block = "~~~mermaid\nflowchart LR\nA --> B\n~~~"
	data := CopyPNG(block)
	if len(data) == 0 || CopyHTML(block) != markdown.DiagramHTML(data) || CopyPNG(block+"\n\nText") != nil {
		t.Fatal("standalone or mixed diagram clipboard representation incorrect")
	}
}
