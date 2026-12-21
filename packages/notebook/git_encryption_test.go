package notebook

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The new version and a reference to the prior encrypted blob should be
// the only paths changed by the first edit. Never upload a second copy.
func checkFirstEdit(t *testing.T, dir, id string) {
	t.Helper()
	path := "notes/" + id + ".md"
	old := strings.TrimSpace(gitCommand(t, dir, "rev-parse", "main^:"+path))
	history := "notes/history/" + id + "/" + old
	if got := gitCommand(t, dir, "diff", "--name-only", "main^", "main"); got != path+"\n"+history+"\n" {
		t.Fatalf("unexpected changes %q", got)
	}
	if strings.TrimSpace(gitCommand(t, dir, "rev-parse", "main:"+history)) != old {
		t.Fatal("re-encrypted prior version")
	}
}

func TestAutomaticEncryptedGitSync(t *testing.T) {
	s, dir := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	first := save(t, a, New())
	second := save(t, a, New())
	await := func(book *Book, want Note) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for !same(book.snapshot()[want.ID], want) || !strings.HasPrefix(book.Status().Git, "Updated ") {
			if time.Now().After(deadline) {
				t.Fatal("automatic sync failed", a.Status(), b.Status())
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	// No explicit sync calls. The first device seeds the branch, the
	// second edits one note, then the first learns about it by polling.
	a.start(nil, 10*time.Millisecond, 250*time.Millisecond)
	await(a, first)
	b.start(nil, 10*time.Millisecond, 250*time.Millisecond)
	await(b, second)
	if !same(b.snapshot()[first.ID], first) || bytes.Equal(a.vault.header, b.vault.header) {
		t.Fatal("did not sync across independently salted notebooks")
	}
	second.Text = "edited on the second device"
	second = save(t, b, second)
	await(a, second)
	checkFirstEdit(t, dir, second.ID)
	if got := gitCommand(t, dir, "rev-list", "--count", "main"); got != "2\n" {
		t.Fatal("redundant encrypted commits", got)
	}
}

func TestGitWrongPasswordAndEmptyBranch(t *testing.T) {
	s, dir := sshRepository(t)
	a := testBook(t, s)
	shared := save(t, a, New())
	syncNow(t, a)
	b, err := openTest(t.TempDir(), "another password", true)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	local := save(t, b, New())
	check := func() {
		t.Helper()
		before := gitCommand(t, dir, "rev-parse", "main")
		if err := b.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), "password") {
			t.Fatalf("expected incorrect password: %v", err)
		}
		if len(b.notes) != 1 || !same(b.notes[local.ID], local) || gitCommand(t, dir, "rev-parse", "main") != before {
			t.Fatal("wrong password changed local or remote data")
		}
	}
	check()
	shared.Trashed = true
	if err := a.Delete(save(t, a, shared)); err != nil {
		t.Fatal(err)
	}
	syncNow(t, a)
	if files := gitCommand(t, dir, "ls-tree", "-r", "--name-only", "main"); files != "notes/"+vaultFile+"\n" {
		t.Fatal("missing password protection for empty notebook")
	}
	check()
}

func commitFixture(t *testing.T, work string) {
	t.Helper()
	gitCommand(t, work, "add", "-A")
	gitCommand(t, work, "-c", "user.name=test", "-c", "user.email=test@localhost", "commit", "-m", "test")
	gitCommand(t, work, "push", "origin", "HEAD:refs/heads/main")
}

func TestGitRejectsVaultRemovalAndReplacement(t *testing.T) {
	s, dir := sshRepository(t)
	a := testBook(t, s)
	n := save(t, a, New())
	syncNow(t, a)
	work := t.TempDir()
	gitCommand(t, work, "clone", dir, ".")
	gitCommand(t, work, "rm", "-r", "notes")
	commitFixture(t, work)
	check := func() {
		t.Helper()
		before := gitCommand(t, dir, "rev-parse", "main")
		if err := a.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), "vault header") {
			t.Fatal("expected vault change to block sync", err)
		}
		if !same(a.notes[n.ID], n) || gitCommand(t, dir, "rev-parse", "main") != before {
			t.Fatal("accepted a replacement notebook")
		}
	}
	check()
	b := testBook(t, s)
	if err := os.MkdirAll(filepath.Join(work, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "notes", vaultFile), b.vault.header, 0600); err != nil {
		t.Fatal(err)
	}
	commitFixture(t, work)
	check()
}

func TestGitRejectsPlaintext(t *testing.T) {
	s, dir := sshRepository(t)
	b := testBook(t, s)
	local := save(t, b, New())
	remote := New()
	remote.Text = "Private text in untrusted Git input"
	work := t.TempDir()
	gitCommand(t, work, "clone", dir, ".")
	folder := filepath.Join(work, "notes")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	putBytes(t, filepath.Join(folder, remote.ID+".md"), encode(remote))
	check := func(want string) {
		t.Helper()
		commitFixture(t, work)
		tip := gitCommand(t, dir, "rev-parse", "main")
		if err := b.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal("expected sync to reject plaintext", err)
		}
		if gitCommand(t, dir, "rev-parse", "main") != tip || len(b.notes) != 1 || !same(b.notes[local.ID], local) {
			t.Fatal("changed local or remote notes while rejecting plaintext")
		}
		if base, err := readBase(gitPath(b.dir, s) + ".base"); err != nil || !base.IsZero() {
			t.Fatal("recorded unauthenticated baseline", base, err)
		}
	}
	check("vault header")
	// Even rejected input from a fetched pack is encrypted in the cache.
	blob := strings.TrimSpace(gitCommand(t, dir, "rev-parse", "main:notes/"+remote.ID+".md"))
	cached := readBytes(t, filepath.Join(gitPath(b.dir, s)+".cache", blob))
	if bytes.Contains(cached, []byte(remote.Text)) {
		t.Fatal("cached plaintext Git data")
	}
	b = reopen(t, b)
	putBytes(t, filepath.Join(folder, vaultFile), b.vault.header)
	check("expected encrypted note")
	// After repair, fetch the authenticated tip without importing its history.
	putBytes(t, filepath.Join(folder, remote.ID+".md"), b.vault.seal(remote))
	commitFixture(t, work)
	syncNow(t, b)
	if len(b.notes) != 2 || !same(b.notes[remote.ID], remote) || !same(readGitNote(t, dir, "main", local.ID), local) {
		t.Fatal("failed to recover after the tip was repaired")
	}
}

func TestRetryConflictAndIdenticalEdits(t *testing.T) {
	b := testBook(t, Settings{})
	old := save(t, b, New())
	base := map[string]Note{old.ID: old}
	draft := old
	draft.Text = "same change"
	local := save(t, b, draft)
	remote := local
	remote.Updated++
	incoming := map[string]Note{old.ID: remote}
	if err := b.merge(base, incoming); err != nil || len(b.notes) != 1 || !same(b.notes[old.ID], remote) {
		t.Fatal("identical changes conflicted", err)
	}
	remote.Text = "actual conflict"
	incoming[old.ID] = remote
	for range 2 {
		if err := b.merge(base, incoming); err != nil || len(b.notes) != 2 {
			t.Fatal("retry lost an edit or duplicated the conflict", err)
		}
	}
}
