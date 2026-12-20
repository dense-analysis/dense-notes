//go:build linux && !android

package notebook

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dense.notes/packages/credentials"
)

func TestDesktopCredentialFallback(t *testing.T) {
	b := testBook(t, Settings{})
	t.Setenv("DENSE_NOTES_HOME", b.dir)
	n := save(t, b, New())
	keys := desktopCredentialStore(b.dir)
	unavailable := credentials.ErrNoService
	keys.read = func(string) ([]byte, error) { return nil, unavailable }
	keys.save = func(string, []byte) error { return unavailable }
	keys.erase = func(string) error { return unavailable }
	var stored []byte
	// The fake OS holds the random key. Only an opaque token can leave it.
	token := bytes.Repeat([]byte("sealed"), 12)
	keys.credential = func(id string, data []byte, seal bool) ([]byte, error) {
		if seal {
			stored = bytes.Clone(data)
			return bytes.Clone(token), nil
		}
		if !bytes.Equal(data, token) {
			return nil, errDevice
		}
		return bytes.Clone(stored), nil
	}
	if err := b.rememberDesktop(keys.store, keys.remove); err != nil {
		t.Fatal(err)
	}
	b.Close()
	for _, path := range []string{keys.path, filepath.Join(b.dir, unlockRecord)} {
		contents := readBytes(t, path)
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 || bytes.Contains(contents, stored) || bytes.Contains(contents, []byte(testPassword)) {
			t.Fatal("stored unprotected device information", path, err)
		}
	}
	// Simulate a locked primary store, even though a fallback exists.
	unavailable = credentials.ErrUnavailable
	id, err := DeviceID(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	if key, err := keys.load(id); key != nil || !errors.Is(err, unavailable) {
		t.Fatal("bypassed a locked primary store", err)
	}
	if err := keys.store(id, make([]byte, 32)); !errors.Is(err, unavailable) {
		t.Fatal("stored an alternative credential while locked")
	}
	unavailable = credentials.ErrNoService
	for range 2 {
		opened, err := trySavedDesktop(keys.load)
		if err != nil || opened == nil {
			t.Fatal("could not unlock offline", err)
		}
		if !same(opened.snapshot()[n.ID], n) {
			t.Fatal("lost an existing note")
		}
		opened.Close()
	}
	// A damaged record cannot start a new vault or erase the notes.
	putBytes(t, keys.path, []byte("bad"))
	if got, err := trySavedDesktop(keys.load); got != nil || err == nil {
		t.Fatal("accepted a damaged credential")
	}
	recovered, err := openTestDesktop(testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	if err := recovered.rememberDesktop(keys.store, keys.remove); err != nil {
		t.Fatal(err)
	}
	if err := recovered.forgetDesktop(keys.remove); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{keys.path, filepath.Join(b.dir, unlockRecord)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("credential still present", path)
		}
	}
	if err := recovered.rememberDesktop(keys.store, keys.remove); err != nil {
		t.Fatal(err)
	}
	// The next successful enrollment into the native keyring clears the fallback.
	unavailable = nil
	if err := recovered.rememberDesktop(keys.store, keys.remove); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keys.path); !os.IsNotExist(err) {
		t.Fatal("retained superseded credentials")
	}
}

func TestDesktopRejectsUnprotectedCredential(t *testing.T) {
	keys := desktopCredentialStore(t.TempDir())
	keys.save = func(string, []byte) error { return credentials.ErrNoService }
	id, key := "unused", bytes.Repeat([]byte("q"), 32)
	for _, ciphertext := range [][]byte{nil, key, append([]byte("header"), key...), bytes.Repeat([]byte("not-the-key"), 5)} {
		keys.credential = func(_ string, _ []byte, seal bool) ([]byte, error) {
			if seal {
				return ciphertext, nil
			}
			return make([]byte, 32), nil
		}
		if err := keys.store(id, key); err == nil {
			t.Fatal("credential did not protect the original key")
		}
		if !bytes.Equal(key, bytes.Repeat([]byte("q"), 32)) {
			t.Fatal("provider modified the borrowed key")
		}
		if _, err := os.Stat(keys.path); !os.IsNotExist(err) {
			t.Fatal("stored unusable credential")
		}
	}
}

func TestSystemdDesktopRestart(t *testing.T) {
	if os.Getenv("DENSE_TEST_SYSTEMD_CREDENTIALS") != "1" {
		t.Skip("requires a disposable systemd credential store")
	}
	dir := t.TempDir()
	t.Setenv("DENSE_NOTES_HOME", dir)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", "")
	b, err := openTestDesktop(testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	n := save(t, b, New())
	if err := b.RememberDevice(); err != nil {
		t.Fatal(err)
	}
	b.Close()
	b, err = TryOpenRememberedDesktop()
	if err != nil || b == nil {
		t.Fatal("failed user-scoped systemd credential restart", err)
	}
	defer b.Close()
	if !same(b.snapshot()[n.ID], n) {
		t.Fatal("wrong note after restart")
	}
	if err := b.ForgetDevice(); err != nil {
		t.Fatal(err)
	}
	if b, err := TryOpenRememberedDesktop(); err != nil || b != nil {
		t.Fatal("retained the saved key", err)
	}
}
