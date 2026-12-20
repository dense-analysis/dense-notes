package notebook

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func differentHost(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestFirstUsePinsHostAcrossRestart(t *testing.T) {
	s, dir := sshRepository(t)
	s.Fingerprint = ""
	// This fixture has no previous trust, like an Android install.
	t.Setenv("SSH_KNOWN_HOSTS", "")
	t.Setenv("HOME", t.TempDir())
	b := testBook(t, s)
	n := save(t, b, New())
	syncNow(t, b)
	pins, err := os.ReadDir(filepath.Join(b.dir, "ssh"))
	if err != nil || len(pins) != 1 {
		t.Fatal("no local host pin", err)
	}
	path := filepath.Join(b.dir, "ssh", pins[0].Name())
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(s.Repository)
	if !strings.HasPrefix(string(key), knownhosts.Normalize(u.Host)+" ssh-ed25519 ") {
		t.Fatalf("unexpected pin: %q", key)
	}
	b = reopen(t, b)
	syncNow(t, b)
	// Simulate a connection to a previously pinned endpoint whose key
	// differs from the one currently offered by the loopback repository.
	changed := knownhosts.Line([]string{u.Host}, differentHost(t)) + "\n"
	if err := os.WriteFile(path, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	n.Text = "must remain local"
	save(t, b, n)
	if err := b.syncGit(t.Context(), b.Settings()); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("accepted changed host: %v", err)
	}
	if readGitNote(t, dir, "main", n.ID).Text == n.Text {
		t.Fatal("uploaded to a host with a different key")
	}
	if check, err := os.ReadFile(path); err != nil || string(check) != changed {
		t.Fatal("replaced saved pin", err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.syncGit(t.Context(), b.Settings()); err == nil {
		t.Fatal("accepted an empty stored pin")
	}
}

func TestPinPerEndpoint(t *testing.T) {
	dir := t.TempDir()
	a, b := differentHost(t), differentHost(t)
	for _, tc := range []struct {
		host   string
		key    ssh.PublicKey
		accept bool
	}{
		{"host:22", a, true},
		{"host:2222", b, true},
		{"elsewhere:22", b, true},
		{"host:22", b, false},
		{"host:2222", a, false},
		{"host:22", a, true},
	} {
		if err := pinHost(dir, tc.host, tc.key); (err == nil) != tc.accept {
			t.Fatalf("pin %s got %v, want accept %v", tc.host, err, tc.accept)
		}
	}
}

func TestCannotSavePinStopsGit(t *testing.T) {
	s, dir := sshRepository(t)
	s.Fingerprint = ""
	b := testBook(t, s)
	save(t, b, New())
	if err := os.WriteFile(filepath.Join(b.dir, "ssh"), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.syncGit(t.Context(), b.Settings()); err == nil {
		t.Fatal("continued without persisting pin")
	}
	if got := gitCommand(t, dir, "branch", "--list"); got != "" {
		t.Fatal("uploaded without persisting pin")
	}
}

func TestKnownHostsMismatchAndRevocation(t *testing.T) {
	s, dir := testRemote(t, true)
	u, _ := url.Parse(s.Repository)
	path := os.Getenv("SSH_KNOWN_HOSTS")
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b := testBook(t, s)
	save(t, b, New())
	for _, entry := range []string{
		knownhosts.Line([]string{u.Host}, differentHost(t)) + "\n",
		"@revoked " + string(key),
		"invalid file\n",
	} {
		if err := os.WriteFile(path, []byte(entry), 0600); err != nil {
			t.Fatal(err)
		}
		if err := b.syncGit(t.Context(), b.Settings()); err == nil {
			t.Fatalf("bypassed known_hosts entry %q", entry)
		}
		if _, err := os.Stat(filepath.Join(b.dir, "ssh")); !os.IsNotExist(err) {
			t.Fatal("stored a rejected host key", err)
		}
	}
	if gitCommand(t, dir, "branch", "--list") != "" {
		t.Fatal("uploaded despite untrusted host")
	}
	if err := os.WriteFile(path, key, 0600); err != nil {
		t.Fatal(err)
	}
	syncNow(t, b)
	// Revocation remains authoritative even after a successful first use.
	if err := os.WriteFile(path, []byte("@revoked "+string(key)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.syncGit(t.Context(), b.Settings()); err == nil {
		t.Fatal("cached key overrode revocation")
	}
}

func TestLegacyFingerprintSurvivesSettings(t *testing.T) {
	s, _ := sshRepository(t)
	b := testBook(t, s)
	prev := s.Fingerprint
	s.Fingerprint = ""
	s.TrashDays = 14
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	if b.Settings().Fingerprint != prev {
		t.Fatal("lost existing host pin")
	}
	syncNow(t, b)
	s.Fingerprint = "SHA256:other"
	if err := b.Configure(s); err == nil || b.Settings().Fingerprint != prev {
		t.Fatal("overwrote legacy pin")
	}
	s.Repository = "git@elsewhere:owner/repo"
	s.Fingerprint = prev
	if err := b.Configure(s); err != nil || b.Settings().Fingerprint != "" {
		t.Fatal("carried pin to another host", err)
	}
}

func TestSSHKeyRedaction(t *testing.T) {
	s, _ := sshRepository(t)
	id, err := auth(t.TempDir(), s)
	if err != nil {
		t.Fatal(err)
	}
	// The SSH signer must never enter serialized application data.
	encoded, err := json.Marshal(id)
	if err != nil || string(encoded) != "{}" {
		t.Fatal("serialized SSH identity")
	}
	invalid := s
	invalid.Repository = "ssh://git:synthetic-sensitive@example.invalid/repo.git"
	if _, err := auth(t.TempDir(), invalid); err == nil || strings.Contains(err.Error(), "synthetic-sensitive") {
		t.Fatal("accepted or exposed inline SSH credentials")
	}
	const malformed = "-----BEGIN synthetic-sensitive KEY-----\nYWJj\n-----END synthetic-sensitive KEY-----\n"
	if err := os.WriteFile(s.KeyPath, []byte(malformed), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := auth(t.TempDir(), s); err == nil || strings.Contains(err.Error(), "synthetic-sensitive") {
		t.Fatal("accepted key or exposed parser diagnostics")
	}
}
