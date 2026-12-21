package notebook

import "slices"

// Counts builds the navigation menu from one consistent snapshot, without
// sending the text of every note across the Android bridge for each view.
func (b *Book) Counts() map[string]int {
	b.mu.Lock()
	defer b.mu.Unlock()
	totals := map[string]int{"All notes": 0, "Archived": 0, "Trash": 0, "Pinned": 0, "Untagged": 0}
	for _, note := range b.notes {
		switch {
		case note.Trashed:
			totals["Trash"]++
		case note.Archived:
			totals["Archived"]++
		default:
			totals["All notes"]++
			if note.Pinned {
				totals["Pinned"]++
			}
			if len(note.Tags) == 0 {
				totals["Untagged"]++
			}
			for i, tag := range note.Tags {
				if !slices.Contains(note.Tags[:i], tag) {
					totals["#"+tag]++
				}
			}
		}
	}
	return totals
}
