package mobile

import "dense.notes/packages/markdown"

// Inline exposes a single active fragment with UTF-16 visible run offsets.
func Inline(source string) string {
	r := markdown.Inline(source)
	if offsets := utf16Offsets(r.Text); offsets != nil {
		for i := range r.Runs {
			r.Runs[i].Start = offsets[r.Runs[i].Start]
		}
	}
	return encode(r)
}

func InlineOffset(source string, offset int64, toSource bool) int64 {
	r := markdown.Inline(source)
	if toSource {
		return int64(utf16Length(source[:r.SourceOffset(byteOffset(r.Text, offset))]))
	}
	return int64(utf16Length(r.Text[:r.VisibleOffset(byteOffset(source, offset))]))
}

func InlineEdit(source, value string, caret int64) string {
	return encodeEdit(markdown.Inline(source).Replace(value, byteOffset(value, caret)))
}

// InlineStar applies the formatted editor's shortcut for a typed asterisk.
func InlineStar(source, value string, caret int64) string {
	return encodeEdit(markdown.Inline(source).TypeStar(value, byteOffset(value, caret)))
}

func RetypeHeading(source string, caret int64) string {
	return encodeEdit(markdown.RetypeHeading(source, byteOffset(source, caret)))
}

// InlineBreak uses source offsets in UTF-16, just like Format.
func InlineBreak(source string, start, end int64) string {
	return encodeEdit(markdown.InlineBreak(source, byteOffset(source, start), byteOffset(source, end)))
}

func InlineFormat(source string, start, end int64, action string) string {
	r := markdown.Inline(source)
	return encodeEdit(r.Format(byteOffset(r.Text, start), byteOffset(r.Text, end), action))
}
