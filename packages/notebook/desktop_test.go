//go:build !android

package notebook

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The packaged desktop process must pull the other client's note, publish
// its own offline change, and persist the result even if rclone is unavailable.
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

	s.Drive = "fixture_unconfigured"
	home := t.TempDir()
	local, err := Open(home)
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
	cmd := exec.CommandContext(ctx, binary)
	cmd.Env = append(os.Environ(), "DENSE_NOTES_HOME="+nativePath(home), "RCLONE_CONFIG="+nativePath(filepath.Join(home, "empty.conf")))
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
	if err != nil || !bytes.Equal(data, encode(remote)) {
		t.Fatalf("desktop failed to save fetched note: %v", err)
	}
}
