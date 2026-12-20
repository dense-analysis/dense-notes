package notebook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reopen(t *testing.T, b *Book) *Book {
	t.Helper()
	b.Close()
	next, err := openTest(b.dir, testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	return next
}

func TestTrashRetention(t *testing.T) {
	b := testBook(t, Settings{})
	if days := b.Settings().TrashDays; days != 30 {
		t.Fatalf("default is %d days", days)
	}
	for _, days := range []int{-1, 1, 9} {
		if b.Configure(Settings{TrashDays: days}) == nil || b.Settings().TrashDays != 30 {
			t.Fatalf("accepted %d days", days)
		}
	}
	if err := b.Configure(Settings{TrashDays: 10}); err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	if b.Settings().TrashDays != 10 {
		t.Fatal("retention not persisted")
	}
	n := New()
	n.Trashed, n.TrashedAt = true, 1
	n = save(t, b, n)
	if n.TrashedAt != n.Updated {
		t.Fatal("moving to Trash did not set its own timestamp")
	}
	deadline := time.UnixMilli(n.TrashedAt).Add(10 * 24 * time.Hour)
	if err := b.pruneTrash(deadline.Add(-time.Millisecond)); err != nil || len(b.List("Trash", "")) != 1 {
		t.Fatal("expired too soon", err)
	}
	n.Trashed = false
	n = save(t, b, n)
	if n.TrashedAt != 0 {
		t.Fatal("restoring kept the timestamp")
	}
	if err := b.pruneTrash(deadline); err != nil || len(b.List("All notes", "")) != 1 {
		t.Fatal("deleted restored note", err)
	}
	n.Trashed = true
	n = save(t, b, n)
	if n.TrashedAt <= 0 {
		t.Fatal("missing timestamp on second move to Trash")
	}
	n.Text = "another change"
	n = save(t, b, n)
	deadline = time.UnixMilli(n.Updated).Add(10 * 24 * time.Hour)
	if err := b.pruneTrash(deadline); err != nil || len(b.List("Trash", "")) != 0 {
		t.Fatal("failed to expire", err)
	}
	if _, err := os.Stat(filepath.Join(b.Folder(), n.ID+".md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("still on disk", err)
	}
}

func TestLegacyTrashGetsFullGracePeriod(t *testing.T) {
	b := testBook(t, Settings{})
	legacy := New()
	legacy.Trashed, legacy.Updated = true, 1
	if err := b.write(legacy); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.dir, "settings.json"), []byte(`{"Drive":"old-remote","Branch":"main"}`), 0600); err != nil {
		t.Fatal(err)
	}
	before := time.Now().UnixMilli()
	b = reopen(t, b)
	stamp := b.notes[legacy.ID].TrashedAt
	if stamp < before || b.Settings().TrashDays != 30 {
		t.Fatal("legacy Trash was not protected")
	}
	if err := b.backup(b.Settings(), func(string, string) error { t.Fatal("used a legacy destination"); return nil }); err == nil {
		t.Fatal("missing migration message")
	}
	b = reopen(t, b)
	if b.notes[legacy.ID].TrashedAt != stamp {
		t.Fatal("legacy timestamp changed on restart")
	}
	if err := b.pruneTrash(time.UnixMilli(stamp).Add(30 * 24 * time.Hour)); err != nil || len(b.notes) != 0 {
		t.Fatal("legacy trash not removed at deadline", err)
	}
}

func TestTrashExpiryWithoutNetwork(t *testing.T) {
	b := testBook(t, Settings{})
	expired := New()
	expired.Trashed, expired.TrashedAt, expired.Updated = true, 1, 1
	if err := b.write(expired); err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	if len(b.notes) != 0 {
		t.Fatal("cold start did not purge")
	}
	b.Start(nil)
	// Simulate an expired note discovered while the app is already open.
	b.mu.Lock()
	err := b.write(expired)
	b.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	b.Run()
	deadline := time.Now().Add(3 * time.Second)
	for len(b.List("Trash", "")) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("running app did not expire trash while offline")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTrashExpirySyncAndConcurrentEdit(t *testing.T) {
	s, dir := sshRepository(t)
	s.TrashDays = 90
	a, b := testBook(t, s), testBook(t, s)
	age := time.Now().Add(-40 * 24 * time.Hour).UnixMilli()
	expired, restored, edited := New(), New(), New()
	for _, n := range []Note{expired, restored, edited} {
		n.Trashed, n.TrashedAt, n.Updated = true, age, age
		if err := a.write(n); err != nil {
			t.Fatal(err)
		}
	}
	syncNow(t, a)
	syncNow(t, b)
	// Device A expires all three offline. B restores one and edits another.
	s.TrashDays = 30
	if err := a.Configure(s); err != nil || len(a.notes) != 0 {
		t.Fatal("shorter period not applied", err)
	}
	a = reopen(t, a)
	restored = b.notes[restored.ID]
	restored.Trashed = false
	save(t, b, restored)
	edited = b.notes[edited.ID]
	edited.Text = "important"
	save(t, b, edited)
	syncNow(t, b)
	syncNow(t, a)
	syncNow(t, b)
	for _, book := range []*Book{a, b} {
		if len(book.notes) != 2 || book.notes[restored.ID].Trashed || book.notes[edited.ID].Text != "important" {
			t.Fatal("lost an edit or resurrected an expired note", book.notes)
		}
	}
	if strings.Contains(gitCommand(t, dir, "ls-tree", "-r", "--name-only", "main"), expired.ID) {
		t.Fatal("expired note remained in Git")
	}
	if prev := readGitNote(t, dir, "main^", expired.ID); prev.ID != expired.ID || !prev.Trashed || prev.TrashedAt != age {
		t.Fatal("previous version missing")
	}
}

func TestLegacyTrashMerge(t *testing.T) {
	b := testBook(t, Settings{})
	old := New()
	old.Trashed, old.Updated = true, 1
	base := map[string]Note{old.ID: old}
	local, remote := old, old
	local.TrashedAt, remote.TrashedAt = 100, 200
	if err := b.write(local); err != nil {
		t.Fatal(err)
	}
	incoming := map[string]Note{old.ID: remote}
	if err := b.merge(base, incoming); err != nil || len(b.notes) != 1 || b.notes[old.ID].TrashedAt != 200 {
		t.Fatal("independent migrations conflicted", err, b.notes)
	}
	if err := b.remove(old.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.merge(base, incoming); err != nil || len(b.notes) != 0 {
		t.Fatal("remote migration resurrected a deletion", err)
	}
	remote.Text = "new text edited in Git"
	incoming[old.ID] = remote
	if err := b.merge(base, incoming); err != nil {
		t.Fatal(err)
	}
	if err := b.pruneTrash(time.Now()); err != nil || b.notes[old.ID].Text != remote.Text {
		t.Fatal("lost remote edit with old metadata", err)
	}
}

func TestDriveSettings(t *testing.T) {
	b := testBook(t, Settings{})
	for _, value := range []string{"", "google-drive:account1", "folder:" + t.TempDir(), "content://provider/document"} {
		if err := b.Configure(Settings{Drive: value}); err != nil {
			t.Fatalf("rejected %q: %v", value, err)
		}
	}
	for _, value := range []string{"legacyremote", "google-drive", "google-drive:", "content://", "folder:relative", "http://host"} {
		if err := b.Configure(Settings{Drive: value}); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}
