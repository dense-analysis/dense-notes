package mobile

import (
	"encoding/json"
	"testing"

	"dense.notes/packages/markdown"
)

func TestMobileInlineOffsets(t *testing.T) {
	const source = "## 🍃 _café_"
	var r markdown.Rich
	if err := json.Unmarshal([]byte(Inline(source)), &r); err != nil || r.Text != "## 🍃 café" || r.Level != 2 || r.Prefix != 3 || len(r.Runs) != 2 || r.Runs[1].Start != 6 || !r.Runs[1].Italic {
		t.Fatal("wrong heading or UTF-16 projection", r, err)
	}
	for visible, raw := range map[int64]int64{0: 0, 3: 3, 5: 5, 6: 6, 7: 8, 10: 12} {
		if InlineOffset(source, visible, true) != raw || InlineOffset(source, raw, false) != visible {
			t.Fatalf("mapping %d ↔ %d", visible, raw)
		}
	}
	var e markdown.Edit
	data := InlineEdit(source, "## 🍃 ca🫖fé", 10)
	if err := json.Unmarshal([]byte(data), &e); err != nil || e.Text != "## 🍃 _ca🫖fé_" || e.Start != 11 || e.End != 11 {
		t.Fatal("UTF-16 edit lost marker", e, err)
	}
	data = InlineFormat(source, 10, 6, "italic")
	if err := json.Unmarshal([]byte(data), &e); err != nil || e.Text != "## 🍃 café" || e.Start != 6 || e.End != 10 {
		t.Fatal("toggle lost selection", e, err)
	}
}

func TestMobileTypedStarAndPaste(t *testing.T) {
	const before, after = "🍵 _one_ *two!", "🍵 one *two*!"
	for _, tc := range []struct {
		edit string
		text string
		pos  int
	}{
		{InlineStar(before, after, 12), "🍵 _one_ **two**!", 16},
		{InlineEdit(before, after, 12), "🍵 _one_ *two*!", 14},
	} {
		var e markdown.Edit
		if err := json.Unmarshal([]byte(tc.edit), &e); err != nil || e.Text != tc.text || e.Start != tc.pos || e.End != tc.pos {
			t.Errorf("wrong source or UTF-16 caret: %+v, %v", e, err)
		}
	}
}

func TestMobileRetypeHeading(t *testing.T) {
	var e markdown.Edit
	if err := json.Unmarshal([]byte(RetypeHeading("##### ## **🍵**", 9)), &e); err != nil || e.Text != "## **🍵**" || e.Start != 3 || e.End != 3 {
		t.Errorf("replacing a heading prefix: %+v, %v", e, err)
	}
}
