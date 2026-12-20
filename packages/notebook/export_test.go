package notebook

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPlaintextExport(t *testing.T) {
	b := testBook(t, Settings{})
	if err := b.ExportPlaintext(io.Discard, nil); err == nil {
		t.Fatal("exported an empty notebook")
	}
	var originals []Note
	for i := range 3 {
		n := New("Trip")
		n.Title = "../duplicate title"
		n.Text = "# Day one ☀\n\n- [ ] Pack\n"
		n.Archived, n.Trashed, n.Pinned = i == 1, i == 2, i == 0
		originals = append(originals, save(t, b, n))
	}
	// Include both sides of an unresolved conflict. A restored notebook
	// should still offer the picker with the same pair of versions.
	stale := originals[0]
	originals[0] = save(t, b, stale)
	stale.Text = "Conflicting itinerary"
	other := save(t, b, stale)
	other.HasConflict = false // Derived by the UI, absent from the file.
	originals = append(originals, other)
	versions := b.Conflicts(stale.ID)
	var dst bytes.Buffer
	var reports []int
	err := b.ExportPlaintext(&dst, func(done, total int) {
		if total != len(originals) {
			t.Fatal("snapshot size changed")
		}
		reports = append(reports, done)
		if done == 0 {
			// The editor must be usable while the export writer runs.
			edit := originals[0]
			edit.Text = "typed during export"
			save(t, b, edit)
			save(t, b, New())
		}
	})
	if err != nil || !slices.Equal(reports, []int{0, 1, 2, 3, 4}) {
		t.Fatal("missing export progress", reports, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(dst.Bytes()), int64(dst.Len()))
	if err != nil || len(archive.File) != len(originals) {
		t.Fatal("wrong ZIP contents", err)
	}
	for _, entry := range archive.File {
		if entry.Mode().Perm() != 0600 {
			t.Fatal("unexpected permissions", entry.Mode())
		}
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, n := range originals {
		name := "notes/" + n.ID + ".md"
		data, err := fs.ReadFile(archive, name)
		if err != nil || !bytes.Equal(data, encode(n)) || !bytes.Contains(data, []byte(n.Text)) || bytes.Contains(data, []byte(testPassword)) {
			t.Fatal("unexpected plaintext note", name, err)
		}
		if n.Revision == "" || bytes.Contains(data, []byte(n.Revision)) || bytes.Contains(data, []byte(`"Revision"`)) {
			t.Fatal("expected a revision only in the client")
		}
		putBytes(t, filepath.Join(dir, name), data)
		if bytes.Contains(readBytes(t, filepath.Join(b.dir, name)), []byte(n.Title)) {
			t.Fatal("export replaced an encrypted note")
		}
	}
	restored, err := Open(dir, "new independent passphrase", true)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if len(versions) != 2 || !slices.EqualFunc(restored.Conflicts(stale.ID), versions, same) {
		t.Fatal("lost conflict while exporting or restoring")
	}
	for _, n := range originals {
		if !same(restored.notes[n.ID], n) {
			t.Fatal("lost note during re-import", n.ID)
		}
	}
	b.Close()
	if err := b.ExportPlaintext(io.Discard, nil); !errors.Is(err, errClosed) {
		t.Fatal("exported a closed book")
	}
}

type limitedDestination struct {
	remaining int
	err       error
}

func (w *limitedDestination) Write(data []byte) (int, error) {
	if len(data) > w.remaining {
		return w.remaining, w.err
	}
	w.remaining -= len(data)
	return len(data), nil
}

func TestPlaintextExportStreamsAndStopsOnFailure(t *testing.T) {
	b := testBook(t, Settings{})
	// Make each entry larger than the compression and output buffers.
	rng := rand.New(rand.NewPCG(1, 2))
	body := make([]byte, 512*1024)
	for i := range body {
		body[i] = byte(' ' + rng.IntN(95))
	}
	for range 3 {
		n := New()
		n.Text = string(body)
		save(t, b, n)
	}
	dest := &limitedDestination{remaining: 64 * 1024, err: errors.New("destination full")}
	last := -1
	err := b.ExportPlaintext(dest, func(done, _ int) { last = done })
	if !errors.Is(err, dest.err) || last != 0 || dest.remaining == 64*1024 {
		t.Fatal("expected incremental writes and failure within the first entry", last, err)
	}
	if entries, err := os.ReadDir(b.dir); err != nil || len(entries) != 2 {
		t.Fatal("unexpected staging files", entries, err)
	}
	if err := b.ExportPlaintext(io.Discard, nil); err != nil {
		t.Fatal("could not retry export", err)
	}
}

func TestExportFinishesImageSnapshotAfterClose(t *testing.T) {
	b := testBook(t, Settings{})
	_, path := attach(t, b, New())
	var data bytes.Buffer
	if err := b.ExportPlaintext(&data, func(done, total int) {
		if done == 0 {
			b.Close()
		}
	}); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(archive, "notes/"+path)
	if err != nil || !bytes.Equal(got, sampleImage(t)) {
		t.Fatal("lost the image on close", err)
	}
}
