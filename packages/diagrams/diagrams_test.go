package diagrams

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestNativePreviews(t *testing.T) {
	for _, source := range []string{
		"flowchart LR\nA[Plan] --> B{Ready?}\nB -->|Yes| C[Go]\nB -->|No| A",
		"sequenceDiagram\nAlice->>Bob: Hello\nBob-->>Alice: Welcome!",
		"stateDiagram-v2\n[*] --> Idle\nIdle --> Active",
		"classDiagram\nAnimal <|-- Duck",
		"pie\n\"Apples\" : 30\n\"Oranges\" : 70",
		"mindmap\n  root((Ideas))\n    Shopping\n    Cooking",
	} {
		img, err := Render(source)
		if err != nil {
			t.Fatalf("render %q: %v", source, err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w < 100 || h < 100 || w > maxSide || h > maxSide || w*h > maxPixels {
			t.Fatalf("unexpected preview size %d × %d", w, h)
		}
		// Check that the preview contains visible ink over an opaque
		// background, including on dark fullscreen surfaces.
		if _, _, _, alpha := img.At(2, 2).RGBA(); alpha != 0xffff {
			t.Fatal("missing diagram background")
		}
		ink := 0
		for y := 0; y < h; y += 4 {
			for x := 0; x < w; x += 4 {
				r, g, b, a := img.At(x, y).RGBA()
				if r+g+b < 3*0xaaaa && a == 0xffff {
					ink++
				}
			}
		}
		if ink < 10 {
			t.Fatalf("blank preview for %q", source)
		}
	}
}

func TestPreviewErrors(t *testing.T) {
	for _, source := range []string{
		"", "   ", "unknownDiagram Private text", "graph TD\nA[Private text", "\xff",
		strings.Repeat("a", maxSource+1), strings.Repeat("\n", maxLines),
	} {
		data, err := PNG(source)
		if err == nil || data != nil || strings.Contains(err.Error(), "Private text") {
			t.Fatalf("unexpected preview or error for invalid input of length %d", len(source))
		}
	}
	_, err := PNG("flowchart TD\nA[")
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("missing error position: %v", err)
	}
}

func TestRasterLimits(t *testing.T) {
	for _, svg := range []string{
		"", "<not-a-diagram/>", "<svg/>", `<svg viewBox="0 0 3"/>`,
		`<svg viewBox="0 0 -1 10"/>`, `<svg viewBox="0 0 NaN 10"/>`,
		`<svg viewBox="0 0 1e200 100"/>`, `<svg viewBox="0 0 8000 8000"/>`,
	} {
		if data, err := rasterize([]byte(svg)); data != nil || err == nil {
			t.Fatalf("accepted invalid or oversized viewport %q", svg)
		}
	}
	data, err := rasterize([]byte(`<svg viewBox="0 0 2000 20"><rect width="100%" height="100%" fill="#fff"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != maxSide || cfg.Height != maxSide/100 {
		t.Fatalf("unexpected scaled preview size: %v, %v", cfg, err)
	}
}
