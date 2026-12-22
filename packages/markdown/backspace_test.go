package markdown

import (
	"strings"
	"testing"
)

func TestChecklistBackspace(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"- [ ] ¦", "¦"},
		{"- [x]¦\n", "¦"},
		{"- [X] ¦\n- [ ] Next", "¦- [ ] Next"},
		{"- [x] A\n- [ ] ¦\n- [x] B", "- [x] A¦\n- [x] B"},
		{"- [ ] 🌿\n- [x] ¦", "- [ ] 🌿¦"},
		{"- [ ] A\r\n- [x] ¦\t\r\n- [ ] B", "- [ ] A¦\r\n- [ ] B"},
		{"- [ ] A\r\n- [x]¦", "- [ ] A¦"},
		{"- [ ] A\n  - [x] ¦\n- [ ] B", "- [ ] A¦\n- [ ] B"},
		{"> 1. [x] A\n> 2. [ ] ¦", "> 1. [x] A¦"},
		{"A\n\n- [x] ¦\n", "A\n¦\n"},
		{"- [x] ¦**Keep**", "¦**Keep**"},
		{"- [ ] A\n- [x] ¦\n  Keep", "- [ ] A\n\n¦\n  Keep"},
		{"~~~\n- [ ] ¦\n~~~", "~~~\n- [ ] ¦\n~~~"},
	} {
		left, right, _ := strings.Cut(tc.before, "¦")
		got := Format(left+right, len(left), len(left), "backspace")
		left, right, _ = strings.Cut(tc.after, "¦")
		if got != (Edit{left + right, len(left), len(left)}) {
			t.Errorf("Backspace in %q got %+v, want %q", tc.before, got, tc.after)
		}
	}
}

func TestBackspaceConsecutiveTasks(t *testing.T) {
	source := "Plan\n- [x] \n- [ ] "
	edit := Edit{source, len(source), len(source)}
	for _, want := range []string{"Plan\n- [x] ", "Plan"} {
		edit = Format(edit.Text, edit.Start, edit.End, "backspace")
		if edit != (Edit{want, len(want), len(want)}) {
			t.Fatalf("Backspace returned %+v, want caret at end of %q", edit, want)
		}
	}
}
