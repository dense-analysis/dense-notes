package notebook

import "testing"

func TestNavigationCounts(t *testing.T) {
	b := testBook(t, Settings{})
	n := New("Pinned", "work")
	n.Pinned = true
	save(t, b, n)
	save(t, b, New())
	n = New("work")
	n.Archived, n.Pinned = true, true
	save(t, b, n)
	n = New("work")
	n.Trashed, n.Archived = true, true
	save(t, b, n)
	counts := b.Counts()
	for _, name := range []string{"All notes", "Pinned", "Untagged", "Archived", "Trash", "#work", "#Pinned"} {
		if counts[name] != len(b.List(name, "")) {
			t.Fatal(counts, name)
		}
	}
}
