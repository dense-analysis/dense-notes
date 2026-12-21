package notebook

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"path/filepath"
	"testing"

	"dense.notes/packages/markdown"
)

func sampleImage(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 14, 7))
	img.Set(1, 1, color.NRGBA{15, 135, 235, 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func attach(t *testing.T, b *Book, n Note) (Note, string) {
	t.Helper()
	path, err := b.AddImage(sampleImage(t))
	if err != nil {
		t.Fatal(err)
	}
	n.Text = markdown.InsertImage(n.Text, len(n.Text), len(n.Text), path).Text
	return save(t, b, n), path
}

func TestLocalImageEncryption(t *testing.T) {
	b := testBook(t, Settings{})
	if _, err := b.AddImage([]byte("invalid")); err == nil {
		t.Fatal("accepted invalid picture")
	}
	n, path := attach(t, b, New())
	other, err := b.AddImage(sampleImage(t))
	if err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	data, err := b.Image(path)
	if err != nil || !bytes.Equal(data, sampleImage(t)) {
		t.Fatal("lost image", err)
	}
	if _, err := b.Image("images/../vault"); err == nil {
		t.Fatal("accepted an invalid path")
	}
	raw, err := b.readImage(path)
	if err != nil || bytes.Contains(raw, data) || !bytes.HasPrefix(raw, []byte(imageMagic)) {
		t.Fatal("expected encrypted data", err)
	}
	putBytes(t, filepath.Join(b.Folder(), other), raw)
	if _, err := b.Image(other); err == nil {
		t.Fatal("image substitution accepted")
	}
	raw[len(raw)-1] ^= 1
	putBytes(t, filepath.Join(b.Folder(), path), raw)
	if _, err := b.Image(path); err == nil {
		t.Fatal("modified image accepted")
	}
	var broken bytes.Buffer
	if err := b.ExportPlaintext(&broken, nil); err == nil {
		t.Fatal("exported a corrupt image")
	}
	if got := b.List("All notes", ""); len(got) != 1 || got[0].Text != n.Text {
		t.Fatal("corrupt image blocked offline editing")
	}
	b.Close()
	if _, err := b.Image(path); err == nil {
		t.Fatal("read while closed")
	}
}

func TestExportWithImagesAndMermaid(t *testing.T) {
	b := testBook(t, Settings{})
	n := New()
	n.Text = markdown.Format("Travel", 0, 0, "mermaid").Text
	n, path := attach(t, b, n)
	// Shared references use exactly one image. Never include a discarded draft.
	extra := New()
	extra.Text, extra.Trashed = n.Text, true
	save(t, b, extra)
	if _, err := b.AddImage(sampleImage(t)); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := b.ExportPlaintext(&buf, nil); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(z.File) != 3 {
		t.Fatal("expected two notes and one shared image", err)
	}
	img, err := fs.ReadFile(z, "notes/"+path)
	if err != nil || !bytes.Equal(img, sampleImage(t)) {
		t.Fatal("wrong exported image", err)
	}
	md, err := fs.ReadFile(z, "notes/"+n.ID+".md")
	if err != nil || !bytes.Contains(md, []byte("flowchart LR")) || !bytes.Equal(md, encode(n)) {
		t.Fatal("wrong diagram format", err)
	}
}
