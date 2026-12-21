//go:build !android

package notebook

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dense.notes/packages/credentials"
	"dense.notes/packages/secret"
)

var errAlreadyOpen = errors.New("this notebook is already open in another window")

func desktopDir() (string, error) {
	dir := os.Getenv("DENSE_NOTES_HOME")
	if dir == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(config, "Dense Notes")
	}
	return dir, nil
}

func DesktopNeedsSetup() (bool, error) {
	dir, err := desktopDir()
	if err != nil {
		return false, err
	}
	return NeedsSetup(dir)
}

func OpenDesktop(password *secret.SecretString, setup bool) (*Book, error) {
	dir, err := desktopDir()
	if err != nil {
		return nil, err
	}
	return openDesktop(dir, password, setup)
}

func openDesktop(dir string, password *secret.SecretString, setup bool) (*Book, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	// Always keep the same inode. Closing the file releases the OS lock,
	// including when a process dies or authentication fails.
	lock, err := os.OpenFile(filepath.Join(dir, "notebook.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockFile(lock); err != nil {
		lock.Close()
		return nil, err
	}
	b, err := openAppBook(dir, password, setup)
	if err != nil {
		lock.Close()
		return nil, err
	}
	b.unlock = lock.Close
	b.Start(b.uploadDrive)
	return b, nil
}

func (b *Book) uploadDrive(target, archive string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	getToken := driveToken
	if strings.HasPrefix(target, desktopDrivePrefix) {
		getToken = b.oauthDriveToken
	}
	return backupToDrive(ctx, target, archive, getToken, &http.Client{}, googleDriveBase, time.Now())
}

// TryOpenRememberedDesktop skips the system store without a local
// unlock record. A missing, locked or stale entry can always fall
// back to the ordinary password form.
func TryOpenRememberedDesktop() (*Book, error) {
	dir, err := desktopDir()
	if err != nil {
		return nil, err
	}
	keys := desktopCredentialStore(dir)
	return trySavedDesktop(keys.load)
}

func trySavedDesktop(load func(string) ([]byte, error)) (*Book, error) {
	dir, err := desktopDir()
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(filepath.Join(dir, unlockRecord))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errDevice
	}
	id, err := DeviceID(dir)
	if err != nil || id == "" {
		return nil, err
	}
	raw, err := load(id)
	key := secret.Take(raw)
	defer key.Destroy()
	if err != nil {
		return nil, err
	}
	if key.Len() == 0 {
		return nil, errors.New("The desktop wallet has no saved key for this notebook. Enter your password to save a new key.")
	}
	password, err := devicePassword(dir, key)
	if err != nil {
		return nil, err
	}
	defer password.Destroy()
	return openDesktop(dir, password, false)
}

func (b *Book) RememberDevice() error {
	keys := desktopCredentialStore(b.dir)
	return b.rememberDesktop(keys.store, keys.remove)
}

func (b *Book) rememberDesktop(store func(string, []byte) error, remove func(string) error) error {
	id, key, wrapped, err := b.enrollment()
	if err != nil {
		return err
	}
	defer key.Destroy()
	if err := key.WithBytes(func(buf []byte) error { return store(id, buf) }); err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(b.dir, unlockRecord), wrapped); err != nil {
		_ = remove(id)
		return err
	}
	return nil
}

func (b *Book) ForgetDevice() error {
	return b.forgetDesktop(desktopCredentialStore(b.dir).remove)
}

func (b *Book) forgetDesktop(remove func(string) error) error {
	v, err := b.sessionVault()
	if err != nil {
		return err
	}
	id, err := deviceID(b.dir, v.header)
	if err != nil {
		return err
	}
	// Even a locked store must not prevent removing the local half.
	return errors.Join(b.ClearDeviceKey(), remove(id))
}

// A secondary OS credential is separate from device.unlock. Both files
// live outside notes/, so neither participates in Git, backups or exports.
type desktopKeys struct {
	path       string
	read       func(string) ([]byte, error)
	save       func(string, []byte) error
	erase      func(string) error
	credential func(string, []byte, bool) ([]byte, error)
}

func desktopCredentialStore(dir string) desktopKeys {
	return desktopKeys{filepath.Join(dir, "device.credential"), credentials.Load, credentials.Store, credentials.Delete, credentials.UserCredential}
}

func (s desktopKeys) load(id string) ([]byte, error) {
	key, err := s.read(id)
	if err != nil && !errors.Is(err, credentials.ErrNoService) {
		clear(key)
		// Never bypass a locked or malfunctioning primary keyring.
		return nil, err
	}
	info, statErr := os.Lstat(s.path)
	if errors.Is(statErr, os.ErrNotExist) {
		return key, err
	}
	// The sidecar identifies the most recent enrollment. The native
	// store could still contain an earlier key from another login.
	clear(key)
	if statErr != nil || !info.Mode().IsRegular() || info.Size() > credentials.MaxCredentialSize {
		return nil, errDevice
	}
	f, err := os.Open(s.path)
	if err != nil {
		return nil, errDevice
	}
	defer f.Close()
	ciphertext, err := io.ReadAll(io.LimitReader(f, credentials.MaxCredentialSize+1))
	if err != nil || len(ciphertext) == 0 || len(ciphertext) > credentials.MaxCredentialSize {
		return nil, errDevice
	}
	return s.credential(id, ciphertext, false)
}

func (s desktopKeys) store(id string, key []byte) error {
	err := s.save(id, key)
	if err == nil {
		// A successful native enrollment supersedes a previous fallback.
		if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if !errors.Is(err, credentials.ErrNoService) {
		return err
	}
	ciphertext, err := s.credential(id, key, true)
	// A broken provider may return the borrowed key itself.
	if len(ciphertext) > 0 && len(key) > 0 && &ciphertext[0] != &key[0] {
		defer clear(ciphertext)
	}
	if err != nil {
		return err
	}
	// Before relying on this host, verify the service can reopen its
	// own user-scoped credential. Never persist an echoed device key.
	if len(ciphertext) <= len(key) || len(ciphertext) > credentials.MaxCredentialSize || bytes.Contains(ciphertext, key) {
		return errDevice
	}
	check, err := s.credential(id, ciphertext, false)
	defer clear(check)
	if err != nil {
		return err
	}
	if !bytes.Equal(check, key) {
		return errDevice
	}
	return atomicWrite(s.path, ciphertext)
}

func (s desktopKeys) remove(id string) error {
	sidecar := os.Remove(s.path)
	err := s.erase(id)
	if sidecar == nil && errors.Is(err, credentials.ErrNoService) {
		return nil
	}
	if errors.Is(sidecar, os.ErrNotExist) {
		return err
	}
	return errors.Join(sidecar, err)
}
