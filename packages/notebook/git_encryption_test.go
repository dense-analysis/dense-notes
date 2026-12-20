package notebook

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
)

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
	if got := gitCommand(t, dir, "diff", "--name-only", "main^", "main"); got != "notes/"+second.ID+".md\n" {
		t.Fatal("changed unrelated ciphertext", got)
	}
	if got := gitCommand(t, dir, "rev-list", "--count", "main"); got != "2\n" {
		t.Fatal("redundant encrypted commits", got)
	}
}

func TestGitWrongPasswordAndEmptyBranch(t *testing.T) {
	s, dir := sshRepository(t)
	a := testBook(t, s)
	shared := save(t, a, New())
	syncNow(t, a)
	b, err := Open(t.TempDir(), "another password", true)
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

func TestLegacyGitMigration(t *testing.T) {
	s, dir := sshRepository(t)
	work := t.TempDir()
	gitCommand(t, work, "clone", dir, ".")
	kept, deleted := New(), New()
	kept.Text = "private legacy content"
	home := t.TempDir()
	for _, folder := range []string{work, home} {
		if err := os.Mkdir(filepath.Join(folder, "notes"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "notes", kept.ID+".md"), encode(kept), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "notes", deleted.ID+".md"), encode(deleted), 0600); err != nil {
		t.Fatal(err)
	}
	commitFixture(t, work)
	legacy := strings.TrimSpace(gitCommand(t, dir, "rev-parse", "main"))
	path := gitPath(home, s)
	if _, err := git.PlainInit(path, true); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, path, "fetch", "--no-tags", dir, "refs/heads/main:"+baseline.String())
	// Simulate a failed migration: the old objects must not be discarded
	// until the baseline is safe and retrying must preserve the local edit.
	if err := os.Mkdir(path+".base", 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(home, testPassword, true); err == nil {
		t.Fatal("ignored baseline write failure")
	}
	if _, err := os.Stat(filepath.Join(path, "objects")); err != nil {
		t.Fatal("discarded previous cache", err)
	}
	if err := os.Remove(path + ".base"); err != nil {
		t.Fatal(err)
	}
	b, err := Open(home, testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if got, err := readBase(path + ".base"); err != nil || got.String() != legacy {
		t.Fatal("lost Git baseline during migration", got, err)
	}
	if _, err := os.Stat(filepath.Join(path, "objects")); !os.IsNotExist(err) {
		t.Fatal("retained old Git cache", err)
	}
	// Importing a plaintext tip must upgrade it even with no new edits.
	peer := testBook(t, s)
	syncNow(t, peer)
	if !same(readGitNote(t, dir, "main", kept.ID), kept) || strings.TrimSpace(gitCommand(t, dir, "rev-parse", "main^")) != legacy {
		t.Fatal("lost note or rewrote plain history")
	}
	// This device deleted a note while offline, before either upgrade.
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	syncNow(t, b)
	syncNow(t, peer)
	if len(peer.notes) != 1 || !same(peer.notes[kept.ID], kept) {
		t.Fatal("lost offline deletion across cache migration", peer.notes)
	}
	if _, err := os.Stat(filepath.Join(path, "objects")); !os.IsNotExist(err) {
		t.Fatal("recreated old Git cache", err)
	}
	// The original plaintext blob in the remote history must only reach
	// the new on-disk cache in encrypted form.
	blob := strings.TrimSpace(gitCommand(t, dir, "rev-parse", legacy+":notes/"+kept.ID+".md"))
	cached, err := os.ReadFile(filepath.Join(path+".cache", blob))
	if err != nil || bytes.Contains(cached, []byte(kept.Text)) {
		t.Fatal("missing or plaintext cached object", err)
	}
	b = reopen(t, b)
	syncNow(t, b)
	if len(b.notes) != 1 || !same(b.notes[kept.ID], kept) {
		t.Fatal("lost migrated notes after restart")
	}
}

func TestGitCacheMigrationRefusesLinks(t *testing.T) {
	dir, target := t.TempDir(), t.TempDir()
	old := gitPath(dir, Settings{})
	if _, err := git.PlainInit(target, true); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Dir(old), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, old); err != nil {
		t.Skip("cannot create test symlink", err)
	}
	if migrateGitCaches(dir) == nil {
		t.Fatal("followed a symbolic link to an unrelated cache")
	}
	if _, err := os.Stat(filepath.Join(target, "objects")); err != nil {
		t.Fatal("removed unrelated Git data", err)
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
