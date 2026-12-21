package notebook

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func versionsFor(t *testing.T, b *Book, id string) []Note {
	t.Helper()
	versions, err := b.Versions(id)
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

func TestOfflineHistoryAndRestore(t *testing.T) {
	b := testBook(t, Settings{})
	n := New("Private tag")
	n.Title, n.Text, n.Pinned = "Private title", "First 🗒", true
	original := save(t, b, n)
	if versions := versionsFor(t, b, n.ID); versions == nil || len(versions) != 0 {
		t.Fatal(versions)
	}
	n = original
	for _, text := range []string{"Working", "Working…", "Working draft"} {
		n.Text = text
		n = save(t, b, n)
	}
	if len(versionsFor(t, b, n.ID)) != 1 {
		t.Fatal("autosave storm")
	}
	n.Title, n.Tags, n.Pinned, n.Trashed, n.Archived = "New", nil, false, true, true
	current := save(t, b, n)
	b = reopen(t, b)
	versions := versionsFor(t, b, n.ID)
	if len(versions) != 2 || versions[0].Text != "Working draft" || !same(versions[1], original) {
		t.Fatal(versions)
	}
	versions[1].Tags[0] = "tampered"
	dir := filepath.Join(b.dir, "history", n.ID)
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil || !validID(f.Name()) || bytes.Contains(data, []byte(original.Title)) ||
			bytes.Contains(data, []byte(original.Tags[0])) || bytes.Contains(data, []byte(original.Text)) {
			t.Fatal("plaintext version or bad file", err)
		}
	}
	if _, err := b.RestoreVersion(current, "../vault"); err == nil {
		t.Fatal("unknown version restored")
	}
	fake := current
	fake.Title, fake.Created, fake.ConflictOf = "tampered", 1, NewID()
	restored, err := b.RestoreVersion(fake, original.Revision)
	if err != nil || restored.Updated <= current.Updated || !sameEdit(restored, original) || restored.Revision == original.Revision {
		t.Fatal(restored, err)
	}
	if _, err = b.RestoreVersion(current, original.Revision); err == nil {
		t.Fatal("stale restoration")
	}
	if !same(versionsFor(t, b, n.ID)[0], current) {
		t.Fatal("restore discarded current version")
	}
	again, err := b.RestoreVersion(restored, current.Revision)
	if err != nil || !sameEdit(again, current) || !again.Trashed || again.TrashedAt <= 0 {
		t.Fatal(again, err)
	}
	if err = b.Delete(again); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("purge retained saved versions", err)
	}
	if _, err = b.Versions(n.ID); err == nil {
		t.Fatal("history of deleted note")
	}
	b.Close()
	if _, err = b.Versions(n.ID); !errors.Is(err, errClosed) {
		t.Fatal(err)
	}
	if _, err = b.RestoreVersion(again, original.Revision); !errors.Is(err, errClosed) {
		t.Fatal(err)
	}
}

func TestHistoryLimitsAndAuthentication(t *testing.T) {
	b := testBook(t, Settings{})
	n := save(t, b, New())
	for i := 0; i < maxVersions+3; i++ {
		n.Pinned = !n.Pinned
		n = save(t, b, n)
	}
	h := versionsFor(t, b, n.ID)
	if len(h) != maxVersions {
		t.Fatal(len(h))
	}
	for i := 1; i < len(h); i++ {
		if h[i-1].Updated <= h[i].Updated {
			t.Fatal("unsorted")
		}
	}
	b.history[n.ID].last = time.Now().Add(-2 * time.Minute)
	n.Text = "changed"
	n = save(t, b, n)
	if versionsFor(t, b, n.ID)[0].Revision == h[0].Revision {
		t.Fatal("continuous typing never made a new version")
	}
	dir := filepath.Join(b.dir, "history", n.ID)
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != maxVersions {
		t.Fatal(err, len(files))
	}
	// Even two authentic versions of the same note cannot be swapped.
	data, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	putBytes(t, filepath.Join(dir, files[1].Name()), data)
	if _, err = b.Versions(n.ID); err == nil {
		t.Fatal("accepted a renamed checkpoint")
	}
	b = reopen(t, b)
	if _, err = b.Versions(n.ID); err == nil || !same(b.notes[n.ID], n) {
		t.Fatal("corrupt history affected current note")
	}
	if retained([]versionRef{{size: historyBudget + 1}, {size: 1}}) != 1 {
		t.Fatal("byte cap")
	}
}

func TestVersionAttachmentsAndCurrentOnlyArchives(t *testing.T) {
	b := testBook(t, Settings{})
	before := save(t, b, New())
	photo, path := attach(t, b, before)
	n := photo
	n.Text = "Removed"
	current := save(t, b, n)
	b = reopen(t, b)
	if !same(versionsFor(t, b, n.ID)[0], photo) {
		t.Fatal("lost image during typing burst")
	}
	var dst bytes.Buffer
	if err := b.ExportPlaintext(&dst, nil); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(dst.Bytes()), int64(dst.Len()))
	if err != nil || len(z.File) != 1 {
		t.Fatal("historical links or images in plaintext export", err)
	}
	exported, err := fs.ReadFile(z, "notes/"+n.ID+".md")
	if err != nil || !bytes.Equal(exported, encode(current)) {
		t.Fatal("wrong ZIP snapshot")
	}
	if err := b.Configure(Settings{Drive: "folder:" + t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	err = b.backup(b.Settings(), func(_, path string) error {
		z, err := zip.OpenReader(path)
		if err != nil {
			return err
		}
		defer z.Close()
		if len(z.File) != 2 {
			t.Fatal("historical links or images in backup")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(b.Folder(), path)); err != nil {
		t.Fatal(err)
	}
	if _, err = b.RestoreVersion(current, photo.Revision); err == nil || !same(b.notes[current.ID], current) {
		t.Fatal("missing historical picture allowed destructive restore")
	}
}
