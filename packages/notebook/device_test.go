//go:build !android

package notebook

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/secret"
)

// Inject a store so ordinary tests never touch a real login keyring.
func TestDesktopRememberAndForget(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DENSE_NOTES_HOME", dir)
	path := filepath.Join(dir, unlockRecord)
	id, err := DeviceID(dir)
	if err != nil || id != "" {
		t.Fatal("fresh install had an identity", err)
	}
	var key []byte
	store := func(name string, data []byte) error {
		if len(name) != 64 || name != id || len(data) != 32 || bytes.Contains(data, []byte(testPassword)) {
			t.Fatal("expected a scoped, random device key")
		}
		key = bytes.Clone(data)
		return nil
	}
	remove := func(name string) error {
		if name != id || key == nil {
			t.Fatal("wrong credential deleted")
		}
		key = nil
		return nil
	}
	load := func(name string) ([]byte, error) {
		if name != id || key == nil {
			t.Fatal("unexpected credential request")
		}
		return bytes.Clone(key), nil
	}
	if b, err := trySavedDesktop(load); b != nil || err != nil {
		t.Fatal("unexpected automatic setup", err)
	}
	b, err := openTestDesktop(testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	id, err = DeviceID(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := save(t, b, New())
	if err = b.rememberDesktop(store, remove); err != nil {
		t.Fatal(err)
	}
	b.Close()
	record := readBytes(t, path)
	if bytes.Contains(record, []byte(testPassword)) || bytes.Contains(record, key) {
		t.Fatal("plaintext in saved unlock")
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("unsafe permissions", err)
	}
	for range 2 {
		b, err = trySavedDesktop(load)
		if err != nil || b == nil {
			t.Fatal("could not reopen", err)
		}
		if !same(b.snapshot()[want.ID], want) || !bytes.Equal(record, readBytes(t, path)) {
			t.Fatal("restart changed notes or credentials")
		}
		b.Close()
	}
	if b, err = openTestDesktop("different password", false); b != nil || err == nil {
		t.Fatal("explicit password bypassed")
	}
	b, err = trySavedDesktop(load)
	if err != nil || b == nil {
		t.Fatal("failed manual unlock lost saved key", err)
	}
	oldKey := key
	if err := b.forgetDesktop(remove); err != nil || key != nil || !same(b.snapshot()[want.ID], want) {
		t.Fatal("forget did not preserve session", err)
	}
	b.Close()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("record left after forget")
	}
	if b, err := trySavedDesktop(load); b != nil || err != nil {
		t.Fatal("expected manual unlock after forgetting", err)
	}
	b, err = openTestDesktop(testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.rememberDesktop(store, remove); err != nil || bytes.Equal(key, oldKey) {
		t.Fatal("expected a fresh device key", err)
	}
	locked := errors.New("locked")
	if err = b.forgetDesktop(func(string) error { return locked }); !errors.Is(err, locked) {
		t.Fatal("lost credential store error")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("locked keyring prevented local removal")
	}
}

func TestDeviceUnlockFailures(t *testing.T) {
	b := testBook(t, Settings{})
	t.Setenv("DENSE_NOTES_HOME", b.dir)
	path := filepath.Join(b.dir, unlockRecord)
	locked := errors.New("locked")
	var stored bool
	store := func(string, []byte) error { stored = true; return nil }
	remove := func(string) error { stored = false; return nil }
	if err := b.rememberDesktop(func(string, []byte) error { return locked }, remove); !errors.Is(err, locked) {
		t.Fatal("ignored locked credential store")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("locked store left a file")
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := b.rememberDesktop(store, remove); err == nil || stored {
		t.Fatal("failed local key write did not roll back credential")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	key, err := b.DeviceKey()
	defer key.Destroy()
	if err != nil {
		t.Fatal(err)
	}
	header := filepath.Join("notes", vaultFile)
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	record := readBytes(t, path)
	putBytes(t, filepath.Join(other, header), b.vault.header)
	putBytes(t, filepath.Join(other, unlockRecord), record)
	if _, err := OpenRemembered(other, key, nil); !errors.Is(err, errDevice) {
		t.Fatal("saved unlock was portable to a copy")
	}
	if b, err := trySavedDesktop(func(string) ([]byte, error) { return nil, locked }); b != nil || !errors.Is(err, locked) {
		t.Fatal("accepted a locked credential")
	}
	if b, err := trySavedDesktop(func(string) ([]byte, error) { return nil, nil }); b != nil || err == nil || !strings.Contains(err.Error(), "no saved key") {
		t.Fatal("missing credential did not explain the password prompt")
	}
	for _, invalid := range []*secret.SecretString{nil, testSecret(t, strings.Repeat("x", 16)), testSecret(t, strings.Repeat("x", 32))} {
		if _, err := OpenRemembered(b.dir, invalid, nil); !errors.Is(err, errDevice) {
			t.Fatal("accepted a wrong key")
		}
	}
	record[len(record)-1] ^= 1
	putBytes(t, path, record)
	if _, err := OpenRemembered(b.dir, key, nil); !errors.Is(err, errDevice) {
		t.Fatal("accepted a modified record")
	}
	record[len(record)-1] ^= 1
	putBytes(t, path, record)
	vaultPath := filepath.Join(b.dir, header)
	otherVault, err := newVault(testSecret(t, testPassword))
	if err != nil {
		t.Fatal(err)
	}
	unsupported := bytes.Clone(b.vault.header)
	unsupported[reservedIndex] = 1
	for _, stale := range [][]byte{otherVault.header, unsupported, nil} {
		putBytes(t, vaultPath, stale)
		if _, err := OpenRemembered(b.dir, key, nil); !errors.Is(err, errDevice) {
			t.Fatal("accepted a stale or unsupported notebook")
		}
	}
	putBytes(t, vaultPath, b.vault.header)
	b.Close()
	if _, err := b.DeviceKey(); !errors.Is(err, errClosed) {
		t.Fatal("enrolled a closed notebook")
	}
}

func TestRememberedDeviceJoinsExistingGitBranch(t *testing.T) {
	s, repo := sshRepository(t)
	peer := testBook(t, s)
	remote := save(t, peer, New())
	syncNow(t, peer)
	local := testBook(t, Settings{})
	draft := save(t, local, New())
	putBytes(t, desktopCredentialStore(local.dir).path, []byte("private device credential"))
	key, err := local.DeviceKey()
	defer key.Destroy()
	if err != nil {
		t.Fatal(err)
	}
	local.Close()
	b, err := OpenRemembered(local.dir, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if bytes.Equal(peer.vault.header, b.vault.header) {
		t.Fatal("expected independent salts")
	}
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for !strings.HasPrefix(b.Status().Git, "Updated ") {
		if time.Now().After(deadline) {
			t.Fatal("automatic Git sync failed", b.Status())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !same(b.snapshot()[remote.ID], remote) || !same(readGitNote(t, repo, "main", draft.ID), draft) {
		t.Fatal("missing notes")
	}
	if paths := gitCommand(t, repo, "ls-tree", "-r", "--name-only", "main"); strings.Contains(paths, unlockRecord) || strings.Contains(paths, "device.credential") {
		t.Fatal("committed saved unlock")
	}
}

func TestDeviceUnlockExcludedFromArchives(t *testing.T) {
	b := testBook(t, Settings{Drive: "google-drive:fixture"})
	n := save(t, b, New())
	key, err := b.DeviceKey()
	defer key.Destroy()
	if err != nil {
		t.Fatal(err)
	}
	record := readBytes(t, filepath.Join(b.dir, unlockRecord))
	putBytes(t, desktopCredentialStore(b.dir).path, []byte("private device credential"))
	check := func(data []byte, count int) {
		t.Helper()
		r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(r.File) != count || containsSecret(t, data, key) || bytes.Contains(data, record) {
			t.Fatal("unexpected archive content", err)
		}
		for _, f := range r.File {
			if f.Name != "notes/"+n.ID+".md" && f.Name != "notes/"+vaultFile {
				t.Fatal("unexpected file", f.Name)
			}
		}
	}
	if err := b.backup(b.Settings(), func(_, path string) error {
		check(readBytes(t, path), 2)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	if err := b.ExportPlaintext(&dst, nil); err != nil {
		t.Fatal(err)
	}
	check(dst.Bytes(), 1)
}

func containsSecret(t *testing.T, data []byte, key *secret.SecretString) bool {
	t.Helper()
	var found bool
	if err := key.WithBytes(func(raw []byte) error { found = bytes.Contains(data, raw); return nil }); err != nil {
		t.Fatal(err)
	}
	return found
}
