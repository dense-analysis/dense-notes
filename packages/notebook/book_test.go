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
	n.Text = "incomplete character \xe2"
	if _, err := b.Save(n); err == nil {
		t.Fatal("wrote unreadable note text")
	}
	b = reopen(t, b)
	if b.notes[n.ID].Text != "" {
		t.Fatal("invalid text replaced a readable note")
	}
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

func TestRememberedNotebookWithoutBackupProvider(t *testing.T) {
	s := Settings{Drive: "google-drive:fixture"}
	b := testBook(t, s)
	n := save(t, b, New())
	key, err := b.DeviceKey()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(key)
	b.Close()
	restarted, err := OpenRemembered(b.dir, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(restarted.Status().Drive, "unavailable") {
		if time.Now().After(deadline) {
			t.Fatal("missing backup provider did not report an error", restarted.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	n.Text = "still editable"
	save(t, restarted, n)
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

func TestSameTimestampDoesNotDiscardChanges(t *testing.T) {
	b := testBook(t, Settings{})
	for _, trash := range []bool{false, true} {
		n := New("tag")
		n.Trashed = trash
		stale := save(t, b, n)
		// An imported edit can keep the timestamp from its old front matter.
		peer := stale
		peer.Text = "incoming"
		if err := b.write(peer); err != nil {
			t.Fatal(err)
		}
		if trash {
			if err := b.Delete(stale); err == nil {
				t.Error("deleted a newer version behind an open Trash view")
			}
			continue
		}
		stale.Text = "still typing"
		copy := save(t, b, stale)
		if copy.ID == stale.ID || b.notes[stale.ID].Text != peer.Text || len(b.Conflicts(copy.ID)) != 2 {
			t.Error("overwrote an incoming edit with the same timestamp")
		}
	}
}

func TestWindowsTextStableAcrossGitAndRestart(t *testing.T) {
	s, dir := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := New()
	n.Text = "Opening\r\n\r\n- [x] First\r\n- [ ] Next\r\n"
	n = save(t, a, n)
	syncNow(t, a)
	first := gitCommand(t, dir, "rev-parse", "main")
	syncNow(t, a)
	syncNow(t, b)
	a = reopen(t, a)
	if a.notes[n.ID].Text != n.Text || b.notes[n.ID].Text != n.Text || gitCommand(t, dir, "rev-parse", "main") != first {
		t.Fatal("line endings changed or produced a redundant commit")
	}
}

// Creating a new notebook on a second device should not bring back a
// discarded welcome note or conflict with a personalized one.
func TestFreshInstallJoinsExistingGuide(t *testing.T) {
	s, repo := sshRepository(t)
	desktop := testBook(t, s)
	n := initialWelcome()
	if err := desktop.write(n); err != nil {
		t.Fatal(err)
	}
	n = desktop.notes[welcomeID]
	for _, action := range []string{"edited", "trashed", "deleted"} {
		switch action {
		case "edited":
			n.Text = "My own guide"
			n = save(t, desktop, n)
		case "trashed":
			n.Trashed = true
			n = save(t, desktop, n)
		case "deleted":
			if err := desktop.Delete(n); err != nil {
				t.Fatal(err)
			}
		}
		syncNow(t, desktop)
		before := gitCommand(t, repo, "rev-parse", "main")
		device := testBook(t, s)
		if err := device.write(initialWelcome()); err != nil {
			t.Fatal(err)
		}
		syncNow(t, device)
		if len(device.notes) != len(desktop.notes) || !same(device.notes[welcomeID], desktop.notes[welcomeID]) ||
			before != gitCommand(t, repo, "rev-parse", "main") {
			t.Errorf("new installation changed the %s guide", action)
		}
	}
}
