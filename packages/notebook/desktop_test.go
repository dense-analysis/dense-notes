//go:build !android

package notebook

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/secret"
)

// The packaged desktop process must pull the other client's note, publish
// its own offline change, and persist the result even if Drive is unavailable.
func TestDesktopRoundTrip(t *testing.T) {
	binary := os.Getenv("DENSE_TEST_DESKTOP")
	if binary == "" {
		t.Skip("set DENSE_TEST_DESKTOP to a built GUI executable")
	}
	s, dir := sshRepository(t)
	peer := testBook(t, s)
	remote := New("Inbox")
	remote.Title = "Remote"
	remote.Text = "- [ ] From the other client"
	remote = save(t, peer, remote)
	syncNow(t, peer)

	s.Drive = "google-drive:unavailable-fixture"
	home := t.TempDir()
	local, err := openTest(home, testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	n := New("Local")
	n.Title = "Draft"
	n.Text = "Offline before launch"
	n = save(t, local, n)
	nativePath := func(path string) string {
		if os.Getenv("DENSE_TEST_WINE") == "1" {
			return "Z:" + strings.ReplaceAll(path, "/", "\\")
		}
		return path
	}
	s.KeyPath = nativePath(s.KeyPath)
	if err = local.Configure(s); err != nil {
		t.Fatal(err)
	}
	local.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--password-stdin")
	cmd.Stdin = strings.NewReader(testPassword + "\n")
	cmd.Env = append(os.Environ(), "DENSE_NOTES_HOME="+nativePath(home))
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	cmd.WaitDelay = time.Second
	ref := "refs/heads/main"
	before := gitCommand(t, dir, "rev-parse", ref)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() { cancel(); <-done }()
	for {
		select {
		case err := <-done:
			done <- err
			t.Fatalf("desktop exited %v: %s", err, output.String())
		case <-time.After(200 * time.Millisecond):
			if gitCommand(t, dir, "rev-parse", ref) == before {
				continue
			}
		}
		break
	}
	// Catch initialization crashes after the background job has finished.
	time.Sleep(2 * time.Second)
	select {
	case err := <-done:
		done <- err
		t.Fatalf("desktop exited %v: %s", err, output.String())
	default:
	}
	syncNow(t, peer)
	if !same(peer.notes[n.ID], n) {
		t.Fatalf("desktop failed to push offline note: %v", peer.notes)
	}
	data, err := os.ReadFile(filepath.Join(home, "notes", remote.ID+".md"))
	if err != nil || bytes.Contains(data, []byte(remote.Text)) {
		t.Fatalf("expected an encrypted fetched note on disk: %v", err)
	}
	reopened, err := openTest(home, testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if !same(reopened.notes[remote.ID], remote) {
		t.Fatal("desktop failed to save fetched note")
	}
}

// The Wayland test enters a password and pastes HTML into the packaged app.
// Verify the saved Markdown by opening the encrypted notebook offline.
func TestWaylandPaste(t *testing.T) {
	home := os.Getenv("DENSE_TEST_WAYLAND")
	if home == "" {
		t.Skip("run make wayland-check in a dedicated display")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := openTest(home, testPassword, false)
		if err != nil {
			t.Fatal(err)
		}
		notes := b.List("All notes", "Pack lunch")
		b.Close()
		if len(notes) == 1 {
			n := notes[0]
			if n.Title != "Trip" || !strings.Contains(n.Text, "**Lake**") ||
				!strings.Contains(n.Text, "- [x] Pack lunch") || strings.Contains(n.Text, "color=") {
				t.Fatalf("unexpected pasted note: %+v", n)
			}
			data, err := os.ReadFile(filepath.Join(home, "notes", n.ID+".md"))
			if err != nil || bytes.Contains(data, []byte("Pack lunch")) {
				t.Fatalf("expected encrypted Markdown on disk: %v", err)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("pasted note did not appear")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestDesktopLockAfterWrongPassword(t *testing.T) {
	t.Setenv("DENSE_NOTES_HOME", t.TempDir())
	b, err := openTestDesktop(testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = openTestDesktop(testPassword, false); err == nil {
		t.Fatal("second desktop window opened")
	}
	b.Close()
	if _, err = openTestDesktop("incorrect", false); err == nil {
		t.Fatal("wrong password accepted")
	}
	b, err = openTestDesktop(testPassword, false)
	if err != nil {
		t.Fatal("failed unlock held the desktop lock", err)
	}
	b.Close()
}

func openTestDesktop(password string, setup bool) (*Book, error) {
	s := secret.FromString(password)
	defer s.Destroy()
	return OpenDesktop(s, setup)
}

func TestDesktopLockBetweenProcesses(t *testing.T) {
	const env = "DENSE_TEST_LOCK_DIR"
	if dir := os.Getenv(env); dir != "" {
		file, err := os.OpenFile(filepath.Join(dir, "notebook.lock"), os.O_RDWR, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err = lockFile(file); !errors.Is(err, errAlreadyOpen) {
			t.Fatal("second process acquired lock", err)
		}
		return
	}
	dir := t.TempDir()
	t.Setenv("DENSE_NOTES_HOME", dir)
	book, err := openTestDesktop(testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestDesktopLockBetweenProcesses$")
	child.Env = append(os.Environ(), env+"="+dir)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("lock test: %v %s", err, output)
	}
}
