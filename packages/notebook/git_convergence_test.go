package notebook

import (
	"context"
	"maps"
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

func TestThreeDeviceConflictSelections(t *testing.T) {
	s, repo := sshRepository(t)
	a, b, c := testBook(t, s), testBook(t, s), testBook(t, s)
	base := save(t, a, New())
	var ids []string
	for _, label := range []string{"Original", "A", "B", "Rejected by everyone"} {
		base.Text = label
		ids = append(ids, save(t, a, base).ID)
	}
	// The first two devices reject the original, so their comparison
	// will have a different root. The third device picks the original.
	for i, book := range []*Book{a, b, c} {
		syncNow(t, book)
		if err := book.Resolve(book.Conflicts(base.ID), []string{ids[(i+1)%3]}); err != nil {
			t.Fatal(err)
		}
	}
	c = reopen(t, c)
	for _, book := range []*Book{a, b, c} {
		syncNow(t, book)
	}
	tip := gitCommand(t, repo, "rev-parse", "main")
	for _, book := range []*Book{a, b, c} {
		syncNow(t, book)
		if len(book.notes) != 4 || len(book.List("Trash", "")) != 1 ||
			!book.notes[ids[3]].Trashed || book.notes[ids[3]].ConflictOf != "" {
			t.Fatalf("lost a choice or restored a common rejection: %+v", book.notes)
		}
		for _, id := range ids[:3] {
			if len(book.Conflicts(id)) != 3 || book.notes[id].groupID() != base.ID {
				t.Fatalf("split comparison: %+v", book.notes)
			}
		}
	}
	if tip != gitCommand(t, repo, "rev-parse", "main") {
		t.Fatal("choices did not converge")
	}
}

func TestThreeDeviceEditsWithMovedCopies(t *testing.T) {
	s, repo := sshRepository(t)
	a, b, c := testBook(t, s), testBook(t, s), testBook(t, s)
	duplicate := save(t, a, New())
	continued := save(t, a, New())
	pictures := save(t, a, New())
	var paths []string
	for i, book := range []*Book{a, b, c} {
		syncNow(t, book)
		duplicate.Text = []string{"A", "B", "A"}[i]
		save(t, book, duplicate)
		_, path := attach(t, book, pictures)
		paths = append(paths, path)
	}
	continued.Text = "A"
	first := save(t, a, continued)
	continued.Text = "B"
	save(t, b, continued)
	syncNow(t, a)
	syncNow(t, b)
	// B has moved A's versions under new IDs. C independently made
	// the same edit as A, while A kept writing before fetching B.
	first.Text = "A2"
	save(t, a, first)
	syncNow(t, c)
	syncNow(t, a)
	tip := gitCommand(t, repo, "rev-parse", "main")
	for _, book := range []*Book{a, b, c} {
		syncNow(t, book)
		if len(book.notes) != 7 || !maps.EqualFunc(book.notes, a.notes, same) {
			t.Fatalf("clients disagree or duplicated edits: %+v", book.notes)
		}
		for id, want := range map[string]string{duplicate.ID: "A", continued.ID: "A2"} {
			versions := book.Conflicts(id)
			seen := map[string]bool{}
			for _, n := range versions {
				seen[n.Text] = true
			}
			if len(versions) != 2 || !seen[want] || !seen["B"] {
				t.Fatalf("expected %q and B: %+v", want, versions)
			}
		}
		if len(book.Conflicts(pictures.ID)) != 3 {
			t.Fatal("lost an independent image edit")
		}
		for _, path := range paths {
			if _, err := book.Image(path); err != nil || len(book.List("All notes", path)) != 1 {
				t.Fatal("lost or duplicated a picture", path, err)
			}
		}
	}
	if tip != gitCommand(t, repo, "rev-parse", "main") {
		t.Fatal("moved copies did not converge")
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

func TestSyncPreservesTrashConflictInEitherOrder(t *testing.T) {
	s, _ := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	left, right := New(), New()
	left.Text, right.Text = "left", "right"
	left, right = save(t, a, left), save(t, a, right)
	syncNow(t, a)
	syncNow(t, b)
	move := func(book *Book, n Note) int64 {
		n.Trashed = true
		return save(t, book, n).TrashedAt
	}
	dates := map[string]int64{"left": move(a, left), "right": move(b, right)}
	left.Text, right.Text = "edited left", "edited right"
	save(t, b, left)
	save(t, a, right)
	for _, book := range []*Book{a, b, a, b} {
		syncNow(t, book)
	}
	for _, book := range []*Book{a, b} {
		active, trash := book.List("All notes", ""), book.List("Trash", "")
		if len(active) != 2 || len(trash) != 2 {
			t.Fatalf("sync changed Trash status: %+v", book.notes)
		}
		for _, n := range trash {
			if n.TrashedAt == 0 || n.TrashedAt != dates[n.Text] {
				t.Fatalf("changed retention date: %+v", n)
			}
		}
		for _, n := range append(active, trash...) {
			if !n.HasConflict || len(book.Conflicts(n.ID)) != 2 {
				t.Fatalf("missing comparison from %q", n.Text)
			}
		}
	}
	// A version in Trash can still be chosen and restored.
	n := a.List("Trash", "left")[0]
	if err := a.Resolve(a.Conflicts(n.ID), []string{n.ID}); err != nil {
		t.Fatal(err)
	}
	syncNow(t, a)
	syncNow(t, b)
	if got := b.notes[n.ID]; got.Trashed || got.TrashedAt != 0 || got.ConflictOf != "" ||
		len(b.Conflicts(n.ID)) != 0 || len(b.List("Trash", "edited left")) != 1 {
		t.Fatalf("failed to restore selected version: %+v", b.notes)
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
