package mobile

import (
	"encoding/json"
	"testing"

	"dense.notes/packages/markdown"
)

func TestMobileListActions(t *testing.T) {
	const source = "- [x] 🍵\n- [ ] 🍋"
	if got := ListAt("- 🍵\n- [X] Lemon", 5); got != "checklist" {
		t.Errorf("list at start of second line = %q", got)
	}
	for _, tc := range []struct {
		action string
		want   markdown.Edit
	}{
		{"indent", markdown.Edit{Text: "- [x] 🍵\n  - [ ] 🍋", Start: 17, End: 19}},
		{"checkAll", markdown.Edit{Text: "- [x] 🍵\n- [x] 🍋", Start: 15, End: 17}},
		{"uncheckAll", markdown.Edit{Text: "- [ ] 🍵\n- [ ] 🍋", Start: 15, End: 17}},
		{"clearChecked", markdown.Edit{Text: "- [ ] 🍋", Start: 6, End: 8}},
	} {
		var got markdown.Edit
		if err := json.Unmarshal([]byte(Format(source, 15, 17, tc.action)), &got); err != nil || got != tc.want {
			t.Errorf("%s got %+v, %v, want %+v", tc.action, got, err, tc.want)
		}
	}
}
