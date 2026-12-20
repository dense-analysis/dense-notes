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

func TestCFHTMLDocument(t *testing.T) {
	const fragment = "<p>🍃 <em>café 茶</em></p>"
	doc := cfHTMLDocument(fragment)
	if cfHTMLFragment(doc) != fragment {
		t.Fatal("could not read the written fragment", doc)
	}
	var start, end, first, last int
	if _, err := fmt.Sscanf(doc, "Version:1.0\r\nStartHTML:%d\r\nEndHTML:%d\r\nStartFragment:%d\r\nEndFragment:%d\r\n", &start, &end, &first, &last); err != nil {
		t.Fatal(err)
	}
	if doc[first:last] != fragment || doc[start:start+6] != "<html>" || doc[end-7:end] != "</html>" || doc[end:] != "\x00" {
		t.Fatal("Windows byte offsets disagree with UTF-8 data", doc)
	}
}
