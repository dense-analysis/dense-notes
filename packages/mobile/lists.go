package mobile

import "dense.notes/packages/markdown"

// ListAt takes a UTF-16 offset in the full Markdown source.
func ListAt(source string, offset int64) string {
	return markdown.ListAt(source, byteOffset(source, offset))
}
