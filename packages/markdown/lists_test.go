package markdown

import "testing"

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
