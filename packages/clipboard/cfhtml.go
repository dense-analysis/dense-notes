package clipboard

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CF_HTML may contain the entire source document around the user's selection.
// The fragment offsets count UTF-8 bytes from the start of the clipboard data.
func cfHTMLFragment(data string) string {
	data, _, _ = strings.Cut(data, "\x00")
	header, _, html := strings.Cut(data, "<")
	start, end := -1, -1
	for line := range strings.FieldsFuncSeq(header, func(r rune) bool { return r == '\r' || r == '\n' }) {
		field, value, _ := strings.Cut(line, ":")
		if field != "StartFragment" && field != "EndFragment" {
			continue
		}
		offset, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			continue
		}
		if field == "StartFragment" {
			start = offset
		} else {
			end = offset
		}
	}
	if start > 0 && (!html || start >= len(header)) && start < end && end <= len(data) && utf8.ValidString(data[start:end]) {
		return data[start:end]
	}
	// Some producers omit offsets or leave placeholder values.
	if _, fragment, ok := strings.Cut(data, "<!--StartFragment-->"); ok {
		body, _, _ := strings.Cut(fragment, "<!--EndFragment-->")
		return body
	}
	if html {
		return data[len(header):]
	}
	return ""
}

// Windows offsets are UTF-8 byte counts measured from the start of the
// fixed-width header. Do not count the final NUL as part of the document.
func cfHTMLDocument(fragment string) string {
	const header = "Version:1.0\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	const before = "<html><head><meta charset=\"utf-8\"></head><body><!--StartFragment-->"
	const after = "<!--EndFragment--></body></html>"
	start := len(fmt.Sprintf(header, 0, 0, 0, 0))
	first := start + len(before)
	last := first + len(fragment)
	return fmt.Sprintf(header, start, last+len(after), first, last) + before + fragment + after + "\x00"
}
