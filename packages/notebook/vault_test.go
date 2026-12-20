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
		if _, err := Open(dir, invalid, true); err == nil {
			t.Fatal("weak password accepted")
		}
	}
	if needs, err := NeedsSetup(dir); !needs || err != nil {
		t.Fatal("initial state", err)
	}
	const password = "  dépôt 密碼 👋🏽 42 !  "
	b, err := Open(dir, password, true)
	if err != nil {
		t.Fatal(err)
	}
	if needs, err := NeedsSetup(dir); needs || err != nil {
		t.Fatal("expected unlock", err)
	}
	if _, err = Open(dir, strings.TrimSpace(password), false); err == nil {
		t.Fatal("opened empty notebook with wrong password")
	}
	if _, err = Open(dir, testPassword, true); err == nil {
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
	if !bytes.Equal(session, make([]byte, len(session))) || len(b.List("All notes", "")) != 0 {
		t.Fatal("closed notebook retained password or notes")
	}
	if _, err := b.Save(n); !errors.Is(err, errClosed) {
		t.Fatal("closed notebook allowed an edit")
	}
	if _, err := Open(dir, testPassword, false); err == nil || strings.Contains(err.Error(), testPassword) {
		t.Fatal("wrong password accepted or echoed")
	}
	if !bytes.Equal(original, readBytes(t, header)) || !bytes.Equal(data, readBytes(t, path)) {
		t.Fatal("files changed after failed authentication")
	}
	b, err = Open(dir, password, false)
	if err != nil || !same(b.notes[n.ID], n) {
		t.Fatal("failed to reopen", err)
	}
	b.Close()
	for _, payload := range [][]byte{nil, data[:len(data)-1], encode(n)} {
		putBytes(t, path, payload)
		if _, err = Open(dir, password, false); err == nil {
			t.Fatal("opened truncated ciphertext or accepted plaintext downgrade")
		}
	}
	putBytes(t, path, data)
	if err := os.Remove(header); err != nil {
		t.Fatal(err)
	}
	if _, err = Open(dir, testPassword, true); err == nil {
		t.Fatal("reset password despite existing ciphertext")
	}
	original[stateIndex] ^= 1
	putBytes(t, header, original)
	if _, err = Open(dir, password, false); err == nil {
		t.Fatal("accepted unauthenticated migration flag")
	}
}

func TestLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	n := New("Personal")
	n.Text, n.Pinned, n.Updated = "Legacy note **body**", true, 22
	path := filepath.Join(folder, n.ID+".md")
	putBytes(t, path, encode(n))
	tempNote := filepath.Join(folder, ".save-1234")
	tempZip := filepath.Join(dir, ".backup-12345.zip")
	other := filepath.Join(dir, ".backup-2026.zip")
	putBytes(t, tempNote, encode(n))
	putBytes(t, tempZip, []byte("PK\x03\x04"+strings.Repeat("\x00", 26)+"notes/"+n.ID+".md"))
	putBytes(t, other, []byte("unrelated"))
	damaged := filepath.Join(folder, "z.md")
	putBytes(t, damaged, []byte("broken file"))
	if _, err := Open(dir, testPassword, true); err == nil {
		t.Fatal("accepted invalid input")
	}
	if needs, err := NeedsSetup(dir); err != nil || !needs || !bytes.Equal(readBytes(t, path), encode(n)) {
		t.Fatal("partial migration before validation", err)
	}
	if err := os.Remove(damaged); err != nil {
		t.Fatal(err)
	}
	b, err := Open(dir, testPassword, true)
	if err != nil || !same(b.notes[n.ID], n) || bytes.Contains(readBytes(t, path), []byte(n.Text)) {
		t.Fatal("legacy note was lost or remained readable", err)
	}
	for _, path := range []string{tempNote, tempZip} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("stale plaintext temporary file", err)
		}
	}
	if string(readBytes(t, other)) != "unrelated" {
		t.Fatal("modified unrelated file")
	}
	// Simulate an interruption between two atomic file replacements.
	putBytes(t, filepath.Join(folder, vaultFile), b.vault.makeHeader(true))
	b.Close()
	next := New()
	next.Archived, next.Text = true, "Second legacy note"
	nextPath := filepath.Join(folder, next.ID+".md")
	putBytes(t, nextPath, encode(next))
	if _, err = Open(dir, "wrong password", false); err == nil || !bytes.Equal(readBytes(t, nextPath), encode(next)) {
		t.Fatal("resumed migration without authentication")
	}
	b, err = Open(dir, testPassword, false)
	if err != nil || !same(b.notes[next.ID], next) || !same(b.notes[n.ID], n) ||
		bytes.Contains(readBytes(t, nextPath), []byte(next.Text)) || b.vault.header[stateIndex] != 0 {
		t.Fatal("failed to complete migration", err)
	}
	b.Close()
}
