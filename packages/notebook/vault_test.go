package notebook

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func putBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestVaultAuth(t *testing.T) {
	dir := t.TempDir()
	for _, invalid := range []string{"", "            ", "密碼太短"} {
		if _, err := openTest(dir, invalid, true); err == nil {
			t.Fatal("weak password accepted")
		}
	}
	if needs, err := NeedsSetup(dir); !needs || err != nil {
		t.Fatal("initial state", err)
	}
	const password = "  dépôt 密碼 👋🏽 42 !  "
	b, err := openTest(dir, password, true)
	if err != nil {
		t.Fatal(err)
	}
	if needs, err := NeedsSetup(dir); needs || err != nil {
		t.Fatal("expected unlock", err)
	}
	if _, err = openTest(dir, strings.TrimSpace(password), false); err == nil {
		t.Fatal("opened empty notebook with wrong password")
	}
	if _, err = openTest(dir, testPassword, true); err == nil {
		t.Fatal("replaced existing password")
	}
	n := New("SecretProject")
	n.Title, n.Text = "Hidden subject", "Surprise 🔑\n- [ ] secret task\n"
	n = save(t, b, n)
	file := n.ID + ".md"
	path := filepath.Join(b.Folder(), file)
	data := readBytes(t, path)
	for _, secret := range []string{password, n.Title, n.Tags[0], n.Text} {
		if bytes.Contains(data, []byte(secret)) || bytes.Contains(b.vault.header, []byte(secret)) {
			t.Fatal("exposed notebook data")
		}
	}
	other := b.vault.seal(n)
	if bytes.Equal(data, other) {
		t.Fatal("expected randomized ciphertext")
	}
	for _, offset := range []int{0, len(noteMagic), len(data) / 2, len(data) - 1} {
		changed := bytes.Clone(data)
		changed[offset] ^= 1
		if _, err := b.vault.open(file, changed); err == nil {
			t.Fatal("tampering succeeded at offset", offset)
		}
	}
	if _, err := b.vault.open(New().ID+".md", data); err == nil {
		t.Fatal("authenticated under the wrong name")
	}
	header := filepath.Join(b.Folder(), vaultFile)
	original := readBytes(t, header)
	session := b.password
	b.Close()
	if session.Len() != 0 || len(b.List("All notes", "")) != 0 {
		t.Fatal("closed notebook retained password or notes")
	}
	if _, err := b.Save(n); !errors.Is(err, errClosed) {
		t.Fatal("closed notebook allowed an edit")
	}
	if _, err := openTest(dir, testPassword, false); err == nil || strings.Contains(err.Error(), testPassword) {
		t.Fatal("wrong password accepted or echoed")
	}
	if !bytes.Equal(original, readBytes(t, header)) || !bytes.Equal(data, readBytes(t, path)) {
		t.Fatal("files changed after failed authentication")
	}
	b, err = openTest(dir, password, false)
	if err != nil || !same(b.notes[n.ID], n) {
		t.Fatal("failed to reopen", err)
	}
	b.Close()
	for _, payload := range [][]byte{nil, data[:len(data)-1], encode(n)} {
		putBytes(t, path, payload)
		if _, err = openTest(dir, password, false); err == nil {
			t.Fatal("opened truncated ciphertext or accepted plaintext downgrade")
		}
	}
	putBytes(t, path, data)
	if err := os.Remove(header); err != nil {
		t.Fatal(err)
	}
	if _, err = openTest(dir, testPassword, true); err == nil {
		t.Fatal("reset password despite existing ciphertext")
	}
	// Even a correctly authenticated header must use supported v1 flags.
	v, err := unlockVault(testSecret(t, password), original)
	if err != nil {
		t.Fatal(err)
	}
	prefix := bytes.Clone(original[:reservedIndex+1])
	prefix[reservedIndex] = 1
	unsupported := append(prefix, v.aead.Seal(nil, nil, nil, prefix)...)
	putBytes(t, header, unsupported)
	if _, err = openTest(dir, password, false); err == nil {
		t.Fatal("accepted unsupported vault flags")
	}
	if !bytes.Equal(readBytes(t, header), unsupported) || !bytes.Equal(readBytes(t, path), data) {
		t.Fatal("rewrote an unsupported vault")
	}
}

func TestSetupRequiresEmptyNotes(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if needs, err := NeedsSetup(dir); err != nil || !needs {
		t.Fatal("expected setup for empty directory", err)
	}
	b, err := openTestApp(dir, testPassword, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	if !same(b.notes[welcomeID], initialWelcome()) {
		t.Fatal("empty notes directory did not receive an encrypted guide")
	}
}

func TestRejectHeaderlessNotes(t *testing.T) {
	n := New("Personal")
	n.Text = "Private note **body**"
	for _, file := range []struct {
		name string
		data []byte
	}{
		{n.ID + ".md", encode(n)},
		{"images/" + n.ID + ".png", sampleImage(t)},
	} {
		dir := t.TempDir()
		folder := filepath.Join(dir, "notes")
		path := filepath.Join(folder, file.name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		putBytes(t, path, file.data)
		if needs, err := NeedsSetup(dir); err == nil || needs || !strings.Contains(err.Error(), "notes/vault") {
			t.Fatal("offered setup over unprotected data", err)
		}
		for _, setup := range []bool{true, false} {
			if _, err := openTest(dir, testPassword, setup); err == nil {
				t.Fatal("opened a notebook with no vault header")
			}
		}
		if _, err := os.Stat(filepath.Join(folder, vaultFile)); !errors.Is(err, os.ErrNotExist) || !bytes.Equal(readBytes(t, path), file.data) {
			t.Fatal("modified files during failed setup", err)
		}
	}
}
