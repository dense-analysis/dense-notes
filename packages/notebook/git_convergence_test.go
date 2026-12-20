package notebook

import (
	"context"
	"os"
	"testing"
)

func TestConcurrentConflictSelections(t *testing.T) {
	s, repo := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := save(t, a, New())
	n.Text = "Original"
	save(t, a, n)
	n.Text = "Other"
	other := save(t, a, n)
	syncNow(t, a)
	syncNow(t, b)
	if err := a.Resolve(a.Conflicts(n.ID), []string{n.ID}); err != nil {
		t.Fatal(err)
	}
	if err := b.Resolve(b.Conflicts(n.ID), []string{other.ID}); err != nil {
		t.Fatal(err)
	}
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	latest := gitCommand(t, repo, "rev-parse", "main")
	syncNow(t, b)
	for _, book := range []*Book{a, b} {
		if len(book.notes) != 2 || len(book.List("All notes", "")) != 2 ||
			len(book.Conflicts(n.ID)) != 2 || len(book.Conflicts(other.ID)) != 2 {
			t.Fatalf("opposing choices lost or duplicated versions: %+v", book.notes)
		}
	}
	if latest != gitCommand(t, repo, "rev-parse", "main") {
		t.Fatal("divergent choices did not converge")
	}
}

func TestSyncPreservesArchivedConflict(t *testing.T) {
	s, _ := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := save(t, a, New())
	syncNow(t, a)
	syncNow(t, b)
	n.Archived = true
	n.Text = "Record"
	save(t, a, n)
	n.Archived = false
	n.Text = "Draft"
	save(t, b, n)
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	for _, book := range []*Book{a, b} {
		if len(book.List("Archived", "Record")) != 1 || len(book.List("All notes", "Draft")) != 1 ||
			len(book.Conflicts(n.ID)) != 2 {
			t.Fatalf("lost archive status during conflict: %+v", book.notes)
		}
	}
	archived := b.List("Archived", "Record")[0]
	if err := b.Resolve(b.Conflicts(archived.ID), []string{archived.ID}); err != nil {
		t.Fatal(err)
	}
	syncNow(t, b)
	syncNow(t, a)
	if len(a.List("Archived", "Record")) != 1 || len(a.List("Trash", "Draft")) != 1 {
		t.Fatal("choosing an archived conflict changed its status")
	}
}

type interleavedLFS struct {
	*fixtureLFS
	afterFetch func()
}

func (l *interleavedLFS) upload(ctx context.Context, data []byte) error {
	if l.afterFetch != nil {
		l.afterFetch()
		l.afterFetch = nil
	}
	return l.fixtureLFS.upload(ctx, data)
}

// The peer wins the push after the first device has fetched, while it
// uploads a new attachment. The rejected writer must retry without force.
func TestRejectedPushRetriesWithConflict(t *testing.T) {
	s, repo := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := save(t, a, New())
	syncNow(t, a)
	syncNow(t, b)
	first, _ := attach(t, a, n)
	n.Text = "Peer wins first push"
	second := save(t, b, n)
	key, err := auth(t.TempDir(), s)
	if err != nil {
		t.Fatal(err)
	}
	l := &interleavedLFS{fixtureLFS: &fixtureLFS{objects: map[string][]byte{}}, afterFetch: func() { syncNow(t, b) }}
	if err := a.syncRepository(t.Context(), s, key, l); err == nil || l.afterFetch != nil {
		t.Fatalf("expected competing push rejection, got %v", err)
	}
	if !same(readGitNote(t, repo, "main", n.ID), second) || !same(a.notes[n.ID], first) {
		t.Fatal("rejected push overwrote an edit")
	}
	a = reopen(t, a)
	for _, book := range []*Book{a, b, a, b} {
		if err := book.syncRepository(t.Context(), s, key, l); err != nil {
			t.Fatal(err)
		}
		if len(book.Conflicts(n.ID)) != 2 || len(book.notes) != 2 {
			t.Fatalf("lost or duplicated edit: %+v", book.notes)
		}
	}
	if count := gitCommand(t, repo, "rev-list", "--count", "main"); count != "3\n" {
		t.Fatal("retries failed to converge", count)
	}
}

// The receive-pack succeeds but the local client cannot record the success.
// A later edit and deletion on this same device should still be recognized.
func TestRecoverAcceptedPushAfterInterruptedBaselineWrite(t *testing.T) {
	s, repo := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := save(t, a, New())
	deleted := save(t, a, New())
	syncNow(t, a)
	key, err := auth(t.TempDir(), s)
	if err != nil {
		t.Fatal(err)
	}
	n, _ = attach(t, a, n)
	deleted.Text = "Edited before interrupted push"
	deleted.Trashed = true
	deleted = save(t, a, deleted)
	path := a.gitCache.path
	l := &interleavedLFS{fixtureLFS: &fixtureLFS{objects: map[string][]byte{}}, afterFetch: func() {
		if err := os.Rename(path, path+".bak"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}}
	sync := func(book *Book) error { return book.syncRepository(t.Context(), s, key, l) }
	if err := sync(a); err == nil || !same(readGitNote(t, repo, "main", n.ID), n) {
		t.Fatalf("expected accepted push then local failure, got %v", err)
	}
	if pending, err := readBase(a.gitCache.pendingPath()); err != nil || pending.String()+"\n" != gitCommand(t, repo, "rev-parse", "main") {
		t.Fatal("lost pending commit", pending, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".bak", path); err != nil {
		t.Fatal(err)
	}
	a = reopen(t, a)
	n.Text += "\nnew local edit"
	n = save(t, a, n)
	if err := a.Delete(deleted); err != nil {
		t.Fatal(err)
	}
	// The interrupted push can already be followed by another commit.
	extra := save(t, b, New("Peer"))
	for _, book := range []*Book{b, a, b} {
		if err := sync(book); err != nil {
			t.Fatal(err)
		}
	}
	for _, book := range []*Book{a, b} {
		if _, err := os.Stat(book.gitCache.pendingPath()); !os.IsNotExist(err) {
			t.Fatal("pending marker not cleared", err)
		}
		if len(book.notes) != 2 || !same(book.notes[n.ID], n) || !same(book.notes[extra.ID], extra) {
			t.Fatalf("duplicated our own edit or resurrected a deletion: %+v", book.notes)
		}
	}
}

func TestPendingCommitWithWrongParent(t *testing.T) {
	s, repo := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := save(t, a, New())
	syncNow(t, a)
	syncNow(t, b)
	n.Text = "Local"
	save(t, a, n)
	n.Text = "Peer"
	save(t, b, n)
	syncNow(t, b)
	other := save(t, b, New("Another change"))
	syncNow(t, b)
	// A marker for the peer's second commit is reachable but does not
	// descend directly from this device's last shared snapshot.
	tip := gitCommand(t, repo, "rev-parse", "main")
	putBytes(t, a.gitCache.pendingPath(), []byte(tip[:len(tip)-1]))
	syncNow(t, a)
	syncNow(t, b)
	for _, book := range []*Book{a, b} {
		if len(book.Conflicts(n.ID)) != 2 || !same(book.notes[other.ID], other) {
			t.Fatalf("wrong marker suppressed an edit: %+v", book.notes)
		}
	}
}

func TestOpposingSelectionsLeaveCommonRejectionsAlone(t *testing.T) {
	b := testBook(t, Settings{})
	n := save(t, b, New())
	n.Text = "Rejected by both"
	save(t, b, n)
	n.Text = "A"
	a := save(t, b, n)
	n.Text = "B"
	c := save(t, b, n)
	base := b.snapshot()
	remote := b.snapshot()
	for id, v := range remote {
		v.Updated++
		v.ConflictOf = ""
		v.Trashed = id != c.ID
		if v.Trashed {
			v.TrashedAt = v.Updated
		}
		remote[id] = v
	}
	if err := b.Resolve(b.Conflicts(n.ID), []string{a.ID}); err != nil {
		t.Fatal(err)
	}
	// The first merge can finish just before a failed baseline write.
	for range 2 {
		if err := b.merge(base, remote); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.notes) != 3 || len(b.Conflicts(n.ID)) != 0 || !b.notes[n.ID].Trashed ||
		len(b.Conflicts(a.ID)) != 2 || len(b.Conflicts(c.ID)) != 2 {
		t.Fatalf("incorrect comparison group: %+v", b.notes)
	}
}
