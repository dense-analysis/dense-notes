package clipboard

import (
	"bytes"
	"testing"
)

func TestNativeClipboard(t *testing.T) {
	image := testNativeClipboard(t)
	bitmap, err := dib(image)
	if err != nil {
		t.Fatal(err)
	}
	format, err := namedFormat("PNG")
	if err != nil || !bytes.HasPrefix(clipboardData(format), image) || !bytes.HasPrefix(clipboardData(8), bitmap) || len(clipboardData(13)) == 0 {
		t.Fatal("missing PNG, CF_DIB or Unicode text", err)
	}
}
