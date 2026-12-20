package mobile

import "dense.notes/packages/markdown"

// ChecklistProgress returns -1 when the note has no tasks.
func ChecklistProgress(source string) float64 { return markdown.ChecklistProgress(source) }
