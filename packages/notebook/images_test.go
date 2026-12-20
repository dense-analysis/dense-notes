package notebook

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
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

func TestArchivesWithImagesAndMermaid(t *testing.T) {
	s := Settings{Drive: "folder:" + t.TempDir()}
	b := testBook(t, s)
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
	for _, plain := range []bool{true, false} {
		var buf bytes.Buffer
		if plain {
			if err := b.ExportPlaintext(&buf, nil); err != nil {
				t.Fatal(err)
			}
		} else if err := b.backup(s, func(_, file string) error { buf.Write(readBytes(t, file)); return nil }); err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		original := sampleImage(t)
		img, err := fs.ReadFile(z, "notes/"+path)
		if err != nil || bytes.Equal(img, original) != plain {
			t.Fatal("wrong archive image", err)
		}
		md, err := fs.ReadFile(z, "notes/"+n.ID+".md")
		if err != nil || bytes.Contains(md, []byte("flowchart LR")) != plain {
			t.Fatal("wrong diagram format", err)
		}
		dir := t.TempDir()
		count := 4
		password := testPassword
		if plain {
			count = 3
			password = "newly restored archive"
		}
		if len(z.File) != count {
			t.Fatal("unexpected files", len(z.File))
		}
		for _, entry := range z.File {
			file := filepath.Join(dir, entry.Name)
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			data, err := fs.ReadFile(z, entry.Name)
			if err != nil {
				t.Fatal(err)
			}
			putBytes(t, file, data)
		}
		restored, err := Open(dir, password, plain)
		if err != nil {
			t.Fatal(err)
		}
		data, err := restored.Image(path)
		if err != nil || !bytes.Equal(data, original) || restored.notes[n.ID].Text != n.Text {
			t.Fatal("restore failed", err)
		}
		if bytes.Contains(readBytes(t, filepath.Join(restored.Folder(), path)), original) {
			t.Fatal("plaintext image after restore")
		}
		restored.Close()
	}
}
