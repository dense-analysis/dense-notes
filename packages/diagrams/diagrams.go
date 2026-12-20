// Package diagrams renders Mermaid source in memory for the native clients.
// The Markdown remains authoritative. No preview is written to disk.
package diagrams

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	mermaid "github.com/arlintdev/go-mermaid"
	"github.com/arlintdev/go-mermaid/raster"
)

const (
	maxSource = 32 << 10
	maxLines  = 512
	maxSVG    = 4 << 20
	maxSide   = 4096
	maxPixels = 4 << 20
)

// Serialize layout and rasterization so a note full of diagrams cannot
// allocate many working canvases at once on a phone.
var renderMu sync.Mutex

var errPreview = errors.New("cannot draw this Mermaid diagram")
var errSize = errors.New("Mermaid diagram too large to preview")

// Render returns a desktop image for a fenced block's contents.
func Render(source string) (image.Image, error) {
	data, err := PNG(source)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}

// PNG returns a preview suitable for the Android bitmap decoder. No links,
// browser callbacks, scripts or external resources are evaluated.
func PNG(source string) (data []byte, err error) {
	if len(source) > maxSource || strings.Count(source, "\n") >= maxLines {
		return nil, errSize
	}
	if strings.TrimSpace(source) == "" || !utf8.ValidString(source) {
		return nil, errors.New("enter Mermaid diagram source")
	}
	renderMu.Lock()
	defer renderMu.Unlock()
	// A malformed block or renderer panic must leave the note editable.
	defer func() {
		if recover() != nil {
			data, err = nil, errPreview
		}
	}()
	svg, err := mermaid.Render(source)
	if err != nil {
		// The error itself can contain note text. Only report the position.
		var pos *mermaid.ParseError
		switch {
		case errors.As(err, &pos):
			return nil, fmt.Errorf("check Mermaid syntax at line %d, column %d", pos.Line, pos.Col)
		case errors.Is(err, mermaid.ErrUnsupported):
			return nil, errors.New("unsupported Mermaid diagram type")
		default:
			return nil, errPreview
		}
	}
	return rasterize(svg)
}

// The rasterizer multiplies its SVG viewBox by the supplied scale. Check
// both axes before it allocates the bitmap. Small drawings get extra detail
// for zooming. Very large layouts fall back to the editable source.
func rasterize(svg []byte) ([]byte, error) {
	if len(svg) > maxSVG {
		return nil, errSize
	}
	token, err := xml.NewDecoder(bytes.NewReader(svg)).Token()
	root, ok := token.(xml.StartElement)
	if err != nil || !ok || root.Name.Local != "svg" {
		return nil, errPreview
	}
	for _, a := range root.Attr {
		if a.Name.Local != "viewBox" {
			continue
		}
		dims := strings.Fields(a.Value)
		if len(dims) != 4 {
			break
		}
		w, errX := strconv.ParseFloat(dims[2], 64)
		h, errY := strconv.ParseFloat(dims[3], 64)
		if errX != nil || errY != nil || !(w > 0 && h > 0) {
			break
		}
		scale := min(3.0, maxSide/w, maxSide/h, math.Sqrt(maxPixels/(w*h)))
		if scale < 0.5 {
			return nil, errSize
		}
		// The SVG rasterizer ignores percentage dimensions. Make the
		// background opaque even in a dark fullscreen viewer.
		size := fmt.Sprintf(`<rect width="%g" height="%g"`, w, h)
		svg = bytes.Replace(svg, []byte(`<rect width="100%" height="100%"`), []byte(size), 1)
		data, err := raster.RasterizeSVG(svg, scale)
		if err != nil {
			return nil, errPreview
		}
		return data, nil
	}
	return nil, errPreview
}
