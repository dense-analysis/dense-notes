package notebook

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func gitCommand(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v %s", args, err, out)
	}
	return string(out)
}

// Temporary loopback-only remote for tests. Use the system Git implementation for
// the other end of the wire, with just the two pack commands and one test key.
func sshRepository(t *testing.T) (Settings, string) {
	return testRemote(t, false)
}

func testRemote(t *testing.T, knownHosts bool) (Settings, string) {
	t.Helper()
	dir := t.TempDir()
	gitCommand(t, dir, "init", "--bare", "-b", "main")
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	client, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyBlock, err := ssh.MarshalPrivateKey(key, "test")
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "test-key")
	if err = os.WriteFile(keyPath, pem.EncodeToMemory(keyBlock), 0600); err != nil {
		t.Fatal(err)
	}
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	host, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if c.User() == "git" && bytes.Equal(k.Marshal(), client.PublicKey().Marshal()) {
			return nil, nil
		}
		return nil, errors.New("wrong test identity")
	}}
	// Offer a second host key first, as on a public Git provider.
	extra, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ssh.NewSignerFromKey(extra)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AddHostKey(other)
	cfg.AddHostKey(host)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// A canceled sync can return while Git is still using the bare repo.
	// Join the accept loop and its pack commands before TempDir removes it.
	ctx := t.Context()
	var server sync.WaitGroup
	t.Cleanup(func() {
		ln.Close()
		server.Wait()
	})
	server.Go(func() {
		for {
			socket, err := ln.Accept()
			if err != nil {
				return
			}
			server.Go(func() {
				defer socket.Close()
				stop := context.AfterFunc(ctx, func() { socket.Close() })
				defer stop()
				_ = socket.SetDeadline(time.Now().Add(60 * time.Second))
				conn, channels, requests, err := ssh.NewServerConn(socket, cfg)
				if err != nil {
					return
				}
				defer conn.Close()
				go ssh.DiscardRequests(requests)
				for ch := range channels {
					if ch.ChannelType() != "session" {
						ch.Reject(ssh.UnknownChannelType, "expected session")
						continue
					}
					channel, reqs, err := ch.Accept()
					if err != nil {
						return
					}
					servePack(channel, reqs, dir)
				}
			})
		}
	})
	s := Settings{Repository: "ssh://git@" + ln.Addr().String() + "/notes.git", Branch: "main", TrashDays: DefaultTrashDays, KeyPath: keyPath, Fingerprint: ssh.FingerprintSHA256(host.PublicKey())}
	if knownHosts {
		s.Fingerprint = ""
		file := filepath.Join(t.TempDir(), "known_hosts")
		line := knownhosts.Line([]string{ln.Addr().String()}, host.PublicKey())
		if err := os.WriteFile(file, []byte(line+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SSH_KNOWN_HOSTS", file)
	}
	return s, dir
}

func TestKnownHosts(t *testing.T) {
	s, _ := testRemote(t, true)
	b := testBook(t, s)
	save(t, b, New())
	syncNow(t, b)
	t.Setenv("SSH_KNOWN_HOSTS", filepath.Join(t.TempDir(), "missing"))
	if err := b.syncGit(t.Context(), s); err == nil {
		t.Fatal("accepted an unknown host")
	}
}

func servePack(ch ssh.Channel, requests <-chan *ssh.Request, dir string) {
	defer ch.Close()
	for r := range requests {
		var req struct{ Command string }
		if r.Type != "exec" || ssh.Unmarshal(r.Payload, &req) != nil {
			r.Reply(false, nil)
			continue
		}
		tool, _, _ := strings.Cut(req.Command, " ")
		if tool != "git-upload-pack" && tool != "git-receive-pack" {
			r.Reply(false, nil)
			return
		}
		r.Reply(true, nil)
		cmd := exec.Command("git", strings.TrimPrefix(tool, "git-"), dir)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = ch, ch, ch.Stderr()
		cmd.WaitDelay = 100 * time.Millisecond
		status := struct{ Code uint32 }{}
		if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
			status.Code = 1
		}
		ch.SendRequest("exit-status", false, ssh.Marshal(status))
		return
	}
}

func testBook(t *testing.T, s Settings) *Book {
	t.Helper()
	b, err := openTest(t.TempDir(), testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Configure(s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}
func syncNow(t *testing.T, b *Book) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := b.syncGit(ctx, b.Settings()); err != nil {
		t.Fatal(err)
	}
}
func save(t *testing.T, b *Book, n Note) Note {
	t.Helper()
	saved, err := b.Save(n)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func readGitNote(t *testing.T, dir, ref, id string) Note {
	t.Helper()
	header := gitCommand(t, dir, "cat-file", "blob", ref+":notes/"+vaultFile)
	v, err := unlockVault(testSecret(t, testPassword), []byte(header))
	if err != nil {
		t.Fatal(err)
	}
	file := id + ".md"
	data := gitCommand(t, dir, "cat-file", "blob", ref+":notes/"+file)
	n, err := v.open(file, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSSHRoundTrip(t *testing.T) {
	s, dir := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	n := New("travel")
	n.Text = "## Plans\n\n- [ ] offline ✈\n\n|A|B|\n|---|---|\n|a|b|"
	n.Title = "Trip"
	n = save(t, a, n)
	syncNow(t, a)
	path := "notes/" + n.ID + ".md"
	if files := gitCommand(t, dir, "ls-tree", "-r", "--name-only", "main"); files != path+"\nnotes/"+vaultFile+"\n" {
		t.Fatal("unexpected files", files)
	}
	data := gitCommand(t, dir, "show", "main:"+path)
	for _, secret := range []string{n.Title, n.Text, n.Tags[0], testPassword} {
		if strings.Contains(data, secret) {
			t.Fatal("plaintext in Git")
		}
	}
	if !same(readGitNote(t, dir, "main", n.ID), n) {
		t.Fatal("changed text")
	}
	syncNow(t, b)
	if !same(b.notes[n.ID], n) {
		t.Fatal("pull mismatch")
	}
	n.Text = "A"
	save(t, a, n)
	n.Text = "B"
	save(t, b, n)
	syncNow(t, b)
	syncNow(t, a)
	syncNow(t, b)
	if len(b.notes) != 2 || len(a.notes) != 2 {
		t.Fatal("expected one separate conflict copy", b.notes)
	}
	values := map[string]bool{}
	for id, n := range a.notes {
		if !same(b.notes[id], n) {
			t.Fatal("not converged")
		}
		values[n.Text] = true
	}
	if !values["A"] || !values["B"] {
		t.Fatal("lost an edit")
	}
	if count := gitCommand(t, dir, "rev-list", "--count", "main"); count != "3\n" {
		t.Fatal("redundant commits", count)
	}
	trashed := b.notes[n.ID]
	trashed.Trashed = true
	trashed = save(t, b, trashed)
	syncNow(t, b)
	syncNow(t, a)
	if len(a.List("Trash", "")) != 1 {
		t.Fatal("trash did not sync")
	}
	if err := b.Delete(trashed); err != nil {
		t.Fatal(err)
	}
	syncNow(t, b)
	syncNow(t, a)
	if len(a.notes) != 1 {
		t.Fatal("purge did not sync")
	}
	gitCommand(t, dir, "fsck", "--strict")
}

func TestHostMismatchDoesNotUpload(t *testing.T) {
	s, dir := sshRepository(t)
	s.Fingerprint = "SHA256:wrong"
	b := testBook(t, s)
	save(t, b, New())
	if err := b.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("expected SSH host mismatch, got %v", err)
	}
	if gitCommand(t, dir, "branch", "--list") != "" {
		t.Fatal("pushed to untrusted host")
	}
}
func TestGitTransport(t *testing.T) {
	for _, url := range []string{"https://host/path", "file:///tmp/repo", "/tmp/dir", "git://remote/x", "git@host:/x;words", "ssh://u:pw@host/path", "ext::cmd"} {
		if validate(Settings{Repository: url, KeyPath: "my-key", Branch: "main"}) == nil {
			t.Fatal("accepted", url)
		}
	}
	for _, url := range []string{"git@host:owner/path.git", "ssh://user@127.0.0.1:1234/notes"} {
		if err := validate(Settings{Repository: url, KeyPath: "my-key", Branch: "main"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRemoteResetPreservesNotes(t *testing.T) {
	s, dir := sshRepository(t)
	b := testBook(t, s)
	save(t, b, New())
	syncNow(t, b)
	second := save(t, b, New())
	syncNow(t, b)
	tip := strings.TrimSpace(gitCommand(t, dir, "rev-parse", "main"))
	gitCommand(t, dir, "update-ref", "refs/heads/main", "main^")
	b = reopen(t, b)
	if err := b.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), "history was rewritten") {
		t.Fatalf("expected warning after remote reset, got %v", err)
	}
	if !same(b.notes[second.ID], second) {
		t.Fatal("reset removed the second note")
	}
	gitCommand(t, dir, "update-ref", "-d", "refs/heads/main")
	if err := b.syncGit(t.Context(), s); err == nil || !strings.Contains(err.Error(), "branch disappeared") {
		t.Fatalf("expected warning after remote deletion, got %v", err)
	}
	gitCommand(t, dir, "update-ref", "refs/heads/main", tip)
	syncNow(t, b)
	if !same(b.notes[second.ID], second) {
		t.Fatal("restoring the branch lost the second note")
	}
}

func TestNewBranchInExistingRepository(t *testing.T) {
	s, dir := sshRepository(t)
	b := testBook(t, s)
	n := save(t, b, New())
	syncNow(t, b)
	branch := "private/notebook"
	s.Branch = branch
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	syncNow(t, b)
	if !same(readGitNote(t, dir, branch, n.ID), n) {
		t.Fatal("new branch lost note")
	}
}
