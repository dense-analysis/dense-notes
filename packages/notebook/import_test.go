package notebook

import (
	"archive/zip"
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func exportForImport(t *testing.T, b *Book) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := b.ExportPlaintext(&buf, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func importZIP(t *testing.T, b *Book, data []byte, progress func(int, int)) ImportResult {
	t.Helper()
	result, err := b.ImportPlaintext(bytes.NewReader(data), int64(len(data)), progress)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPlaintextImportRoundTrip(t *testing.T) {
	source, b := testBook(t, Settings{}), testBook(t, Settings{TrashDays: 10})
	for _, book := range []*Book{source, b} {
		if err := book.writeWelcome(); err != nil {
			t.Fatal(err)
		}
	}
	n := New("Plan", "京都")
	n.Title, n.Text, n.Pinned = "Trip / ☀", "- [ ] Travel\r\n\r\n~~~mermaid\r\nflowchart LR\r\nA-->B\r\n~~~", true
	photo, path := attach(t, source, n)
	archived := New()
	archived.Title, archived.Text, archived.Archived = n.Title, photo.Text, true
	save(t, source, archived)
	trash := New()
	trash.Created, trash.Updated, trash.Trashed, trash.TrashedAt = 1, 2, true, 2
	if err := source.write(trash); err != nil {
		t.Fatal(err)
	}
	// Export both current conflict choices, excluding earlier checkpoints.
	stale := save(t, source, New())
	edit := stale
	edit.Text = "First version"
	save(t, source, edit)
	stale.Text = "Other version"
	save(t, source, stale)

	data := exportForImport(t, source)
	start := time.Now().UnixMilli()
	last := -1
	total := len(source.notes)
	result := importZIP(t, b, data, func(done, count int) {
		if count != total || done < last || done > total {
			t.Fatal("invalid note progress", done, count)
		}
		last = done
	})
	if last != total || result.Added != total-1 || result.Skipped != 1 || result.Conflicts != 0 {
		t.Fatal("unexpected import summary", result, last)
	}
	b = reopen(t, b)
	if !maps.EqualFunc(source.notes, b.notes, unchanged) || b.notes[trash.ID].TrashedAt < start ||
		len(b.Conflicts(stale.ID)) != 2 || len(versionsFor(t, b, stale.ID)) != 0 || b.Settings().TrashDays != 10 {
		t.Fatal("lost metadata, imported history or replaced settings")
	}
	raw, err := b.Image(path)
	if err != nil || !bytes.Equal(raw, sampleImage(t)) {
		t.Fatal("missing shared image after restart", err)
	}
	file := filepath.Join(b.Folder(), photo.ID+".md")
	if bytes.Contains(readBytes(t, file), []byte(photo.Title)) ||
		bytes.Contains(readBytes(t, filepath.Join(b.Folder(), path)), raw) {
		t.Fatal("stored imported content in plaintext")
	}
	before := b.Status().Version
	result = importZIP(t, b, data, nil)
	if result.Skipped != total || result.Added != 0 || result.Conflicts != 0 || b.Status().Version != before {
		t.Fatal("re-import changed existing notes", result)
	}
	b.Close()
	if _, err := b.ImportPlaintext(bytes.NewReader(data), int64(len(data)), nil); !errors.Is(err, errClosed) {
		t.Fatal("import after close", err)
	}
}

func TestPlaintextImportDuringEditingAndSync(t *testing.T) {
	s, _ := sshRepository(t)
	b, peer := testBook(t, s), testBook(t, s)
	original, path := attach(t, b, New("Trip"))
	data := exportForImport(t, b)
	syncNow(t, b)
	syncNow(t, peer)
	// Regenerating either timestamp must not create a conflict.
	current := original
	current.Created--
	current = save(t, b, current)
	if importZIP(t, b, data, nil).Skipped != 1 || !same(b.notes[original.ID], current) {
		t.Fatal("import replaced a more recent save")
	}
	// Leave the editor usable while the ZIP is read. Keep both versions
	// if a local edit arrives before the import publishes the note.
	edited := false
	result := importZIP(t, b, data, func(done, total int) {
		if done == 0 && !edited {
			current.Text = "Typed during import"
			current = save(t, b, current)
			edited = true
		}
	})
	if !edited || result.Added != 1 || result.Conflicts != 1 || result.Skipped != 0 || !same(b.notes[current.ID], current) {
		t.Fatal("import lost a local edit", result)
	}
	b = reopen(t, b)
	if importZIP(t, b, data, nil).Skipped != 1 || len(b.Conflicts(current.ID)) != 2 {
		t.Fatal("retry duplicated a conflict")
	}
	syncNow(t, b)
	syncNow(t, peer)
	choices := peer.Conflicts(current.ID)
	var keep string
	for _, choice := range choices {
		if choice.Text == original.Text && choice.ConflictOf == current.ID {
			keep = choice.ID
		}
	}
	if len(choices) != 2 || keep == "" || !same(peer.notes[current.ID], current) {
		t.Fatal("import conflict did not reach peer")
	}
	if err := peer.Resolve(choices, []string{keep}); err != nil {
		t.Fatal(err)
	}
	syncNow(t, peer)
	syncNow(t, b)
	raw, err := b.Image(path)
	if err != nil || !bytes.Equal(raw, sampleImage(t)) || !b.notes[current.ID].Trashed ||
		len(b.Conflicts(keep)) != 0 || b.notes[keep].Text != original.Text {
		t.Fatal("conflict resolution lost the imported version", err)
	}
}

type importEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func makeImportZIP(t *testing.T, entries ...importEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Store}
		header.SetMode(entry.mode)
		out, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPlaintextImportFromAnotherTool(t *testing.T) {
	// No calls to the exporter or its header encoder. A Windows archive
	// may include directory entries and put the image before the note.
	const id = "5a81a68c-a6be-4eac-b7e3-8e8cdf0bb458"
	const path = "images/026b610e-8479-4e8c-9c2f-44e041805712.png"
	const body = "# Map\r\n\r\n![Plan](" + path + ")\r\n"
	const note = "---\r\n" +
		`{"ID":"` + id + `","Title":"Café","Tags":["Trip"],"Created":1000,"Updated":2000,` +
		`"Pinned":true,"Archived":false,"Trashed":false}` + "\r\n---\r\n" + body
	data := makeImportZIP(t,
		importEntry{"notes/", nil, os.ModeDir | 0700},
		importEntry{"notes/images/", nil, os.ModeDir | 0700},
		importEntry{"notes/" + path, sampleImage(t), 0600},
		importEntry{"notes/" + id + ".md", []byte(note), 0600},
	)
	b := testBook(t, Settings{})
	result := importZIP(t, b, data, nil)
	b = reopen(t, b)
	n := b.notes[id]
	raw, err := b.Image(path)
	if result.Added != 1 || n.Text != body || n.Title != "Café" || !n.Pinned || len(b.List("#Trip", "")) != 1 ||
		n.Created != 1000 || n.Updated != 2000 || err != nil || !bytes.Equal(raw, sampleImage(t)) {
		t.Fatal("failed to read an independently prepared ZIP", result, err)
	}
}

func TestPlaintextImportRejectsInvalidArchives(t *testing.T) {
	b := testBook(t, Settings{Drive: "folder:" + t.TempDir()})
	original, path := attach(t, b, New())
	var backup []byte
	if err := b.backup(b.Settings(), func(_, file string) error {
		backup = readBytes(t, file)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	n := New()
	n.Text, n.Updated = "Expected text", n.Created
	first := importEntry{"notes/" + n.ID + ".md", encode(n), 0600}
	other := New()
	missing := "images/" + NewID() + ".png"
	other.Text, other.Updated = "![]("+missing+")", other.Created
	link := importEntry{"notes/" + other.ID + ".md", encode(other), 0600}
	image := importEntry{"notes/" + missing, sampleImage(t), 0600}
	other.Text = "![](" + path + ")"
	collision := importEntry{link.name, encode(other), 0600}
	jpg := "images/" + NewID() + ".jpg"
	other.Text = "![](" + jpg + ")"
	mismatch := importEntry{link.name, encode(other), 0600}
	other.Text = "Plain text"
	invalid := other
	invalid.Updated = -1
	with := func(rest ...importEntry) []byte {
		return makeImportZIP(t, append([]importEntry{first}, rest...)...)
	}
	header := readBytes(t, filepath.Join(b.Folder(), vaultFile))
	before := b.Status().Version
	for name, data := range map[string][]byte{
		"empty":           makeImportZIP(t),
		"truncated":       with()[:24],
		"backup":          backup,
		"traversal":       with(importEntry{"notes/../settings.json", []byte("{}"), 0600}),
		"backslash":       with(importEntry{"notes\\..\\settings.json", nil, 0600}),
		"keys":            with(importEntry{"keys/private", nil, 0600}),
		"duplicate":       with(first),
		"symlink":         with(link, importEntry{image.name, image.data, os.ModeSymlink | 0600}),
		"wrong ID":        with(importEntry{link.name, first.data, 0600}),
		"bad timestamp":   with(importEntry{link.name, encode(invalid), 0600}),
		"malformed":       with(importEntry{link.name, []byte("no header"), 0600}),
		"invalid UTF8":    with(importEntry{link.name, append(encode(other), 0xff), 0600}),
		"bad checksum":    bytes.Replace(with(), []byte("Expected text"), []byte("Modified text"), 1),
		"missing image":   with(link),
		"unused image":    with(image),
		"invalid image":   with(link, importEntry{image.name, []byte("invalid"), 0600}),
		"wrong extension": with(mismatch, importEntry{"notes/" + jpg, sampleImage(t), 0600}),
		"duplicate image": with(link, image, image),
		"image collision": with(collision, importEntry{"notes/" + path, welcomePicture, 0600}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := b.ImportPlaintext(bytes.NewReader(data), int64(len(data)), nil); err == nil {
				t.Fatal("accepted invalid ZIP")
			}
			if b.Status().Version != before || len(b.notes) != 1 || !same(b.notes[original.ID], original) {
				t.Fatal("validation failure imported a partial note set")
			}
		})
	}
	b = reopen(t, b)
	raw, err := b.Image(path)
	if err != nil || !bytes.Equal(raw, sampleImage(t)) || len(b.notes) != 1 ||
		!same(b.notes[original.ID], original) || !bytes.Equal(header, readBytes(t, filepath.Join(b.Folder(), vaultFile))) {
		t.Fatal("invalid import changed files on disk", err)
	}
}

func TestPlaintextImportSizeLimits(t *testing.T) {
	// Forge only ZIP directory sizes. The index must reject excessive
	// budgets before any entry is read or expanded.
	for _, tc := range []struct {
		name       string
		notes      int
		noteBytes  uint64
		images     int
		imageBytes uint64
		ok         bool
	}{
		{"within limits", 4, 64 << 20, 409, 20 << 20, true},
		{"one note", 1, 64<<20 + 1, 0, 0, false},
		{"one image", 1, 500, 1, 20<<20 + 1, false},
		{"note budget", 5, 64 << 20, 0, 0, false},
		{"image budget", 1, 500, 410, 20 << 20, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := zip.NewWriter(&buf)
			for i := range tc.notes + tc.images {
				id := NewID()
				name, size := "notes/"+id+".md", tc.noteBytes
				if i >= tc.notes {
					name, size = "notes/images/"+id+".png", tc.imageBytes
				}
				if _, err := w.CreateRaw(&zip.FileHeader{Name: name, UncompressedSize64: size}); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := inspectExport(bytes.NewReader(buf.Bytes()), int64(buf.Len())); (err == nil) != tc.ok {
				t.Fatal("unexpected ZIP size validation result", err)
			}
		})
	}
}

func TestPlaintextImportProtectsExistingFiles(t *testing.T) {
	source := testBook(t, Settings{})
	a, path := attach(t, source, New())
	b := save(t, source, New())
	data := exportForImport(t, source)
	// Obstruct the last note in the export. An unrecognized file on disk
	// must survive a failed import even when it isn't in the open book.
	first, last := min(a.ID, b.ID)+".md", max(a.ID, b.ID)+".md"
	t.Run("closed while reading", func(t *testing.T) {
		target := testBook(t, Settings{})
		_, err := target.ImportPlaintext(bytes.NewReader(data), int64(len(data)), func(done, total int) {
			if done == 1 {
				target.Close()
			}
		})
		if !errors.Is(err, errClosed) || len(reopen(t, target).notes) != 0 {
			t.Fatal("published a partial import after close", err)
		}
	})
	for _, kind := range []string{"file", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			target := testBook(t, Settings{})
			name := filepath.Join(target.Folder(), last)
			if kind == "symlink" {
				external := filepath.Join(t.TempDir(), "outside")
				putBytes(t, external, []byte("unrelated"))
				if err := os.Symlink(external, name); err != nil {
					t.Skip("symlink unavailable", err)
				}
			} else {
				putBytes(t, name, []byte("unrelated"))
			}
			if _, err := target.ImportPlaintext(bytes.NewReader(data), int64(len(data)), nil); err == nil {
				t.Fatal("overwrote an existing file")
			}
			if string(readBytes(t, name)) != "unrelated" || len(target.notes) != 0 {
				t.Fatal("failed import changed existing data")
			}
			for _, file := range []string{first, path} {
				if _, err := os.Lstat(filepath.Join(target.Folder(), file)); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("left a partial import", file, err)
				}
			}
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			if result := importZIP(t, target, data, nil); result.Added != 2 {
				t.Fatal("failed to retry", result)
			}
		})
	}
}

func TestImportUndatedNotesOnTwoDevices(t *testing.T) {
	s, _ := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	id := NewID()
	name := "notes/" + id + ".md"
	archive := func(header, body string) []byte {
		return makeImportZIP(t, importEntry{name, []byte("---\n" + header + "\n---\n" + body), 0600})
	}
	bad := archive(`{"ID":"`+id+`","Text":"the only body"}`, "")
	if _, err := a.ImportPlaintext(bytes.NewReader(bad), int64(len(bad)), nil); err == nil || len(a.notes) != 0 {
		t.Fatal("silently dropped the body")
	}
	zip := archive(`{"ID":"`+id+`","Title":"Packing","Tags":["Trip"]}`, "- [ ] Pack a charger")
	importZIP(t, a, zip, nil)
	syncNow(t, a)
	importZIP(t, b, zip, nil)
	if a.notes[id].Created == 0 || a.notes[id].Created == b.notes[id].Created {
		t.Fatal("expected distinct import times")
	}
	syncNow(t, b)
	syncNow(t, a)
	if len(a.notes) != 1 || len(b.notes) != 1 || !same(a.notes[id], b.notes[id]) {
		t.Fatal("independent imports created a conflict")
	}
}

func TestImportAndGitImageCollision(t *testing.T) {
	b := testBook(t, Settings{})
	_, path := attach(t, b, New())
	dir, err := b.imageDir(false)
	if err != nil {
		t.Fatal(err)
	}
	// Git discovered the image was missing before import installed it.
	if err := b.installGitImage(dir, path, welcomePicture, b.vault.sealImage(path, welcomePicture)); err == nil {
		t.Fatal("Git replaced a different imported image")
	}
	raw := sampleImage(t)
	if err := b.installGitImage(dir, path, raw, b.vault.sealImage(path, raw)); err != nil {
		t.Fatal(err)
	}
	got, err := b.Image(path)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("lost installed image", err)
	}
}
