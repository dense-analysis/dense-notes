package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/png"
)

// dib makes a 24-bit Windows CF_DIB with a BITMAPINFOHEADER, uncompressed
// BGR scanlines in bottom-up order and zero padding to a DWORD boundary.
func dib(data []byte) ([]byte, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4<<20 {
		return nil, errors.New("invalid clipboard diagram")
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	rgb := image.NewRGBA(bounds)
	draw.Draw(rgb, bounds, image.White, image.Point{}, draw.Src)
	draw.Draw(rgb, bounds, src, image.Point{}, draw.Over)
	w, h := cfg.Width, cfg.Height
	stride := (w*3 + 3) &^ 3
	out := make([]byte, 40+h*stride)
	binary.LittleEndian.PutUint32(out, 40)
	binary.LittleEndian.PutUint32(out[4:], uint32(w))
	binary.LittleEndian.PutUint32(out[8:], uint32(h))
	binary.LittleEndian.PutUint16(out[12:], 1)
	binary.LittleEndian.PutUint16(out[14:], 24)
	binary.LittleEndian.PutUint32(out[20:], uint32(h*stride))
	for y := range h {
		line := out[40+(h-1-y)*stride:]
		for x := range w {
			c := rgb.RGBAAt(x, y)
			line[3*x], line[3*x+1], line[3*x+2] = c.B, c.G, c.R
		}
	}
	return out, nil
}
