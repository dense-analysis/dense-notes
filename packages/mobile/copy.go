package mobile

import "dense.notes/packages/markdown"

func CopyHTML(source string) string { return markdown.CopyHTML(source) }

func InlineSelection(source string, start, end int64) string {
	r := markdown.Inline(source)
	return r.Selection(byteOffset(r.Text, start), byteOffset(r.Text, end))
}

func CopyPNG(source string) []byte { return markdown.CopyPNG(source) }
