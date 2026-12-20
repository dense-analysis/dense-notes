package notebook

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const testPassword = "dense-fixture-42"

func TestOfflineRestart(t *testing.T) {
	b := testBook(t, Settings{})
	note := New(ParseTags("work, #Paris, work, ")...)
	note.Title = "Résumé"
	note.Text = "---\n# A title\n\n- [x] Write\n\n**Après**\n"
	note.Pinned = true
	saved := save(t, b, note)
	reopened, err := Open(b.dir, testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if !same(reopened.notes[note.ID], saved) || !slices.Equal(reopened.Tags(), []string{"Paris", "work"}) {
		t.Fatal("note did not survive restart")
	}
	if len(reopened.List("#Paris", "APRÈS")) != 1 || len(reopened.List("Pinned", "")) != 1 || len(reopened.List("Untagged", "")) != 0 {
		t.Fatal("filter mismatch")
	}
	saved.Archived = true
	saved = save(t, reopened, saved)
	if len(reopened.List("All notes", "")) != 0 || len(reopened.List("Archived", "")) != 1 {
		t.Fatal("archive failed")
	}
	if reopened.Delete(saved) == nil {
		t.Fatal("purged active note")
	}
	if files, _ := os.ReadDir(b.Folder()); len(files) != 2 || files[0].Name() != note.ID+".md" || files[1].Name() != vaultFile {
		t.Fatal(files)
	}
}

func TestSaveDuringRemoteChange(t *testing.T) {
	b := testBook(t, Settings{})
	first := save(t, b, New())
	edit := first
	edit.Text = "from peer"
	save(t, b, edit)
	first.Text = "unsaved local"
	copy := save(t, b, first)
	if copy.ID == first.ID || b.notes[first.ID].Text != "from peer" || copy.Text != "unsaved local" {
		t.Fatal("stale save discarded an edit")
	}
}

func TestFailedWritePreservesState(t *testing.T) {
	b := testBook(t, Settings{})
	n := save(t, b, New())
	if err := os.Rename(b.Folder(), filepath.Join(b.dir, "unavailable")); err != nil {
		t.Fatal(err)
	}
	n.Text = "cannot save"
	if _, err := b.Save(n); err == nil || b.notes[n.ID].Text != "" {
		t.Fatal("failed write was marked saved")
	}
	n.ID = "../escape"
	if _, err := b.Save(n); err == nil {
		t.Fatal("unexpected path accepted")
	}
}

func TestAutomaticSyncDuringStalledBackup(t *testing.T) {
	s, dir := sshRepository(t)
	s.Drive = "google-drive:fixture"
	b := testBook(t, s)
	n := New()
	n.Title = "Pending"
	n = save(t, b, n)
	started, unblock := make(chan struct{}, 1), make(chan struct{})
	defer close(unblock)
	b.Start(func(string, string) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-unblock
		return nil
	})
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("backup didn't start")
	}
	n.Text = "Saving while Drive hangs"
	n = save(t, b, n)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if strings.HasPrefix(b.Status().Git, "Updated ") {
			if same(readGitNote(t, dir, "main", n.ID), n) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("stalled backup blocked automatic Git sync", b.Status())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestPreserveOtherFilesAndRejectBadRemote(t *testing.T) {
	s, dir := sshRepository(t)
	work := t.TempDir()
	gitCommand(t, work, "clone", dir, ".")
	commit := func() {
		t.Helper()
		gitCommand(t, work, "add", "-A")
		gitCommand(t, work, "-c", "user.name=test", "-c", "user.email=test@localhost", "commit", "-m", "setup")
		gitCommand(t, work, "push", "origin", "HEAD:refs/heads/main")
	}
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	commit()
	b := testBook(t, s)
	n := save(t, b, New())
	syncNow(t, b)
	if data := gitCommand(t, dir, "show", "main:README.md"); data != "keep me" {
		t.Fatal("unrelated file changed")
	}
	gitCommand(t, work, "pull", "--ff-only", "origin", "main")
	if err := os.WriteFile(filepath.Join(work, "notes", n.ID+".md"), []byte("bad header"), 0600); err != nil {
		t.Fatal(err)
	}
	commit()
	if err := b.syncGit(t.Context(), s); err == nil || !same(b.notes[n.ID], n) {
		t.Fatal("bad remote note changed local state")
	}
}
