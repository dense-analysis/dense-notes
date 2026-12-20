package mobile

import (
	"encoding/json"
	"testing"

	"dense.notes/packages/markdown"
)

// Exercise the Android sequence of visible UTF-16 selection, source offsets,
// Enter, then caret restoration. Reversed selections can span multiple styles.
func TestInlineBreakAndRestoreCaret(t *testing.T) {
	for _, tc := range []struct {
		source                 string
		left, right            int64
		want                   string
		rawCaret, visibleCaret int64
	}{
		{"**🛶湾**\nNext", 2, 2, "**🛶**\n**湾**\nNext", 7, 3},
		{"🛶 _café_\nNext", 5, 5, "🛶 _ca_\n_fé_\nNext", 8, 6},
		{"**A🫖** and _B🌿_\nNext", 9, 1, "**A**\n_🌿_\nNext", 6, 2},
		{"_lake_\n\n**after**", 5, 5, "_lake_\n\n\n**after**", 8, 6},
	} {
		l, r := InlineOffset(tc.source, tc.left, true), InlineOffset(tc.source, tc.right, true)
		var got markdown.Edit
		if err := json.Unmarshal([]byte(InlineBreak(tc.source, l, r)), &got); err != nil {
			t.Fatal(err)
		}
		if got.Text != tc.want || got.Start != got.End || int64(got.Start) != tc.rawCaret ||
			InlineOffset(got.Text, int64(got.Start), false) != tc.visibleCaret {
			t.Errorf("Enter in %q returned %+v", tc.source, got)
		}
	}
}
