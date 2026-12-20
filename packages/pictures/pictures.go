// Package pictures validates and previews local raster images on both clients.
// The notebook stores the original file, independently of any scaled preview.
package pictures

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"regexp"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	MaxBytes  = 20 << 20
	MaxPixels = 24_000_000
)

// Only application-generated relative paths can resolve to an image.
// User-entered links, arbitrary files and original filenames stay outside it.
var pathPattern = regexp.MustCompile(`^images/[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\.(?:png|jpg|gif|webp|bmp|tiff)$`)

func ValidPath(path string) bool { return pathPattern.MatchString(path) }

// Validate detects the extension from the encoded bytes and decodes the
// image to catch a valid header followed by truncated or corrupt data.
func Validate(data []byte) (string, error) {
	_, ext, err := decode(data)
	return ext, err
}

// Decode loads one still frame, including the first frame of a GIF.
func Decode(data []byte) (image.Image, error) {
	img, _, err := decode(data)
	return img, err
}

func decode(data []byte) (image.Image, string, error) {
	if len(data) > MaxBytes {
		return nil, "", errors.New("choose an image no larger than 20 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	ext := format
	switch format {
	case "jpeg":
		ext = "jpg"
	case "png", "gif", "webp", "bmp", "tiff":
	default:
		return nil, "", errors.New("choose a JPEG, PNG, GIF, WebP, BMP or TIFF image")
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", errors.New("cannot read this image")
	}
	// Check dimensions before allocating the pixel buffer, without a
	// potential integer overflow from multiplying arbitrary dimensions.
	if cfg.Width > MaxPixels/cfg.Height {
		return nil, "", errors.New("choose an image of at most 24 megapixels")
	}
	img, actual, err := image.Decode(bytes.NewReader(data))
	if err != nil || actual != format {
		return nil, "", errors.New("cannot decode this image")
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 || w > MaxPixels/h {
		return nil, "", errors.New("invalid image dimensions")
	}
	return img, ext, nil
}

// Thumbnail fits within a maxSide square and never enlarges the original.
func Thumbnail(data []byte, maxSide int) (image.Image, error) {
	if maxSide < 1 {
		return nil, errors.New("invalid preview size")
	}
	img, err := Decode(data)
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	long := max(w, h)
	if long <= maxSide {
		return img, nil
	}
	scale := func(side int) int {
		return max(1, int((int64(side)*int64(maxSide)+int64(long)/2)/int64(long)))
	}
	out := image.NewNRGBA(image.Rect(0, 0, scale(w), scale(h)))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out, nil
}

// ThumbnailPNG provides a common preview format for the Android bitmap API.
func ThumbnailPNG(data []byte, maxSide int) ([]byte, error) {
	img, err := Thumbnail(data, maxSide)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// PNG converts the original dimensions to a still PNG.
func PNG(data []byte) ([]byte, error) { return ThumbnailPNG(data, MaxPixels) }
