package notebook

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGitHistoryOfflineImageAndConcurrentRestore(t *testing.T) {
	s, repo := sshRepository(t)
	a := testBook(t, s)
	original, path := attach(t, a, New("secret"))
	n := original
	n.Text = "New version"
	n = save(t, a, n)
	syncNow(t, a)
	b := testBook(t, s)
	syncNow(t, b)
	b = reopen(t, b)
	h := versionsFor(t, b, n.ID)
	if len(h) != 1 || !same(original, h[0]) {
		t.Fatal(h)
	}
	tree := gitCommand(t, repo, "ls-tree", "-r", "--name-only", "main")
	if strings.Contains(tree, original.Revision) || !strings.Contains(tree, "notes/history/"+n.ID+"/") {
		t.Fatal(tree)
	}
	if raw, err := b.Image(path); err != nil || !bytes.Equal(raw, sampleImage(t)) {
		t.Fatal("offline history image", err)
	}
	// No network call on restore. A changed peer will be compared at sync.
	restored, err := b.RestoreVersion(n, h[0].Revision)
	if err != nil || !sameEdit(restored, original) {
		t.Fatal(restored, err)
	}
	n.Text = "Peer update"
	peer := save(t, a, n)
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	choices := a.Conflicts(n.ID)
	if len(choices) != 2 {
		t.Fatal(choices)
	}
	var peerCopy Note
	for _, choice := range choices {
		if choice.Text == peer.Text {
			peerCopy = choice
		}
	}
	if peerCopy.ConflictOf == "" || len(versionsFor(t, a, peerCopy.ID)) == 0 {
		t.Fatal("missing peer history")
	}
	if err := a.Resolve(choices, []string{peerCopy.ID}); err != nil {
		t.Fatal(err)
	}
	old := versionsFor(t, a, peerCopy.ID)
	from := slices.IndexFunc(old, func(v Note) bool { return v.Text == original.Text })
	if from == -1 {
		t.Fatal(old)
	}
	selected := a.notes[peerCopy.ID]
	result, err := a.RestoreVersion(selected, old[from].Revision)
	if err != nil || result.HasConflict || result.ConflictOf != "" || result.Trashed || result.Text != original.Text {
		t.Fatal(result, err)
	}
	syncNow(t, a)
	syncNow(t, b)
	tip := gitCommand(t, repo, "rev-parse", "main")
	syncNow(t, a)
	if gitCommand(t, repo, "rev-parse", "main") != tip || !same(b.notes[result.ID], result) ||
		len(b.List("Trash", "")) != 1 || len(b.Conflicts(result.ID)) != 0 {
		t.Fatal("stale history reopened a conflict")
	}
	if !slices.EqualFunc(versionsFor(t, a, result.ID), versionsFor(t, b, result.ID), same) {
		t.Fatal("versions failed to converge")
	}
}

func TestBrokenDraftDoesNotBlockSyncOfCorrection(t *testing.T) {
	s, _ := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := New()
	n.Text = "![](images/" + NewID() + ".png)"
	n = save(t, a, n)
	n.Text = "Fixed"
	n = save(t, a, n)
	syncNow(t, a)
	syncNow(t, b)
	if !same(n, b.notes[n.ID]) {
		t.Fatal("corrected draft never synced")
	}
}

func TestInvalidGitHistoryRejectedBeforeMerge(t *testing.T) {
	s, repo := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	old := save(t, a, New())
	syncNow(t, a)
	syncNow(t, b)
	edit := old
	edit.Text = "Unseen change"
	save(t, a, edit)
	syncNow(t, a)
	work := t.TempDir()
	gitCommand(t, work, "clone", repo, ".")
	dir := filepath.Join(work, "notes", "history", old.ID)
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	// Replace a valid version with an encrypted blob for a different
	// note and update the name to the appropriate Git object ID.
	if err := os.Remove(filepath.Join(dir, files[0].Name())); err != nil {
		t.Fatal(err)
	}
	fake := a.vault.seal(New())
	temp := filepath.Join(dir, "temp")
	putBytes(t, temp, fake)
	hash := strings.TrimSpace(gitCommand(t, work, "hash-object", temp))
	if err := os.Rename(temp, filepath.Join(dir, hash)); err != nil {
		t.Fatal(err)
	}
	commitFixture(t, work)
	if err := b.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), "authenticate") {
		t.Fatal(err)
	}
	if !same(b.notes[old.ID], old) || len(versionsFor(t, b, old.ID)) != 0 {
		t.Fatal("accepted a partial merge")
	}
}
