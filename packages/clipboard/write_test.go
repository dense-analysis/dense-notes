package clipboard

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func clipboardPicture(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	img.Set(0, 1, color.NRGBA{0, 0, 255, 255})
	img.Set(1, 1, color.NRGBA{0, 255, 0, 255})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestClipboardBitmap(t *testing.T) {
	b, err := dib(clipboardPicture(t))
	if err != nil || len(b) != 56 || binary.LittleEndian.Uint32(b) != 40 || binary.LittleEndian.Uint32(b[4:]) != 2 ||
		binary.LittleEndian.Uint32(b[8:]) != 2 || binary.LittleEndian.Uint16(b[12:]) != 1 || binary.LittleEndian.Uint16(b[14:]) != 24 ||
		binary.LittleEndian.Uint32(b[20:]) != 16 {
		t.Fatal("invalid BITMAPINFOHEADER", b, err)
	}
	// Blue then green in the bottom row, red then white on top. Each
	// row has two padding bytes and transparent pixels use white.
	if !bytes.Equal(b[40:], []byte{255, 0, 0, 0, 255, 0, 0, 0, 0, 0, 255, 255, 255, 255, 0, 0}) {
		t.Fatal("wrong row order, BGR channels, padding or alpha", b[40:])
	}
	if _, err := dib([]byte("invalid")); err == nil {
		t.Fatal("accepted a malformed PNG")
	}
}

const clipboardText = "🍃 Café"
const clipboardHTML = "<p><strong>🍃 Café</strong></p>"

// Only enable on a disposable display. Never replace a user's clipboard.
func testNativeClipboard(t *testing.T) []byte {
	t.Helper()
	if os.Getenv("DENSE_TEST_CLIPBOARD") != "1" {
		t.Skip("requires an isolated display")
	}
	image := clipboardPicture(t)
	if err := WriteHTML(clipboardText, clipboardHTML); err != nil || HTML() != clipboardHTML {
		t.Fatal("cannot read back formatted text", err)
	}
	if err := WriteImage(clipboardText, clipboardHTML, image); err != nil || HTML() != clipboardHTML {
		t.Fatal("native image lost the HTML alternative", err)
	}
	return image
}
