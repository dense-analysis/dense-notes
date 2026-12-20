package pictures

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func TestRasterFormatsAndThumbnails(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 120, G: 40, B: 60, A: 255})
	img.Set(1, 0, img.At(0, 0))
	for _, ext := range []string{"png", "jpg", "gif", "tiff", "bmp", "webp"} {
		var buf bytes.Buffer
		var err error
		switch ext {
		case "png":
			err = png.Encode(&buf, img)
		case "jpg":
			err = jpeg.Encode(&buf, img, nil)
		case "gif":
			err = gif.Encode(&buf, img, nil)
		case "tiff":
			err = tiff.Encode(&buf, img, nil)
		case "bmp":
			err = bmp.Encode(&buf, img)
		case "webp":
			// Same two RGB pixels encoded with libwebp.
			data, _ := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAQAAAAdQlOKVp/+BiOh/AAA=")
			buf.Write(data)
		}
		if err != nil {
			t.Fatal(err)
		}
		data := bytes.Clone(buf.Bytes())
		if format, err := Validate(data); err != nil || format != ext || !ValidPath("images/4978f372-65ec-4cc4-8823-f87c7ebacd20."+format) {
			t.Fatalf("%s detected as %q: %v", ext, format, err)
		}
		still, err := PNG(data)
		if err != nil {
			t.Fatal(err)
		}
		if size, err := png.DecodeConfig(bytes.NewReader(still)); err != nil || size.Width != 2 || size.Height != 1 {
			t.Fatalf("invalid PNG conversion %s: %v", ext, err)
		}
		preview, err := ThumbnailPNG(data, 1)
		if err != nil {
			t.Fatal(err)
		}
		if size, err := png.DecodeConfig(bytes.NewReader(preview)); err != nil || size.Width != 1 || size.Height != 1 || !bytes.Equal(data, buf.Bytes()) {
			t.Fatalf("invalid preview %s: %v", ext, err)
		}
	}
}

func TestImageLimits(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4, 8))); err != nil {
		t.Fatal(err)
	}
	img, err := Thumbnail(buf.Bytes(), 4)
	if err != nil || img.Bounds() != image.Rect(0, 0, 2, 4) {
		t.Fatal("lost aspect ratio", err)
	}
	large := bytes.Clone(buf.Bytes())
	binary.BigEndian.PutUint32(large[16:], 6000)
	binary.BigEndian.PutUint32(large[20:], 5000)
	binary.BigEndian.PutUint32(large[29:], crc32.ChecksumIEEE(large[12:29]))
	if size, err := png.DecodeConfig(bytes.NewReader(large)); err != nil || size.Width != 6000 {
		t.Fatal("invalid fixture")
	}
	for _, fixture := range [][]byte{nil, []byte("<svg/>"), large, buf.Bytes()[:35], make([]byte, MaxBytes+1)} {
		if ext, err := Validate(fixture); err == nil || ext != "" {
			t.Fatalf("accepted invalid image as %s", ext)
		}
	}
}
