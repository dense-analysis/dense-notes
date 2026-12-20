package clipboard

import (
	"fmt"
	"testing"
)

func TestCFHTMLSelection(t *testing.T) {
	const header = "Version:1.0\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	const before = "<html><body>Café "
	const want = "<b>茶</b>"
	const after = " excluded</body></html>\x00"
	start := len(fmt.Sprintf(header, 0, 0)) + len(before)
	data := fmt.Sprintf(header, start, start+len(want)) + before + want + after
	if got := cfHTMLFragment(data); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCFHTMLFallback(t *testing.T) {
	for data, want := range map[string]string{
		"StartFragment:-1\nEndFragment:999\n<!--StartFragment-->text<!--EndFragment-->outside": "text",
		"StartFragment:12\rEndFragment:3\r<p>example</p>\x00padding":                           "<p>example</p>",
		"StartFragment:invalid\nEndFragment:29":                                                "",
		"<p>test</p>":                                                                          "<p>test</p>",
	} {
		if got := cfHTMLFragment(data); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
