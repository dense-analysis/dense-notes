//go:build !android

package notebook

import (
	"errors"
	"os"
	"path/filepath"

	"dense.notes/packages/credentials"
	"github.com/gofrs/flock"
)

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

func OpenDesktop(password string, setup bool) (*Book, error) {
	dir, err := desktopDir()
	if err != nil {
		return nil, err
	}
	return openDesktop(dir, []byte(password), setup)
}

func openDesktop(dir string, password []byte, setup bool) (*Book, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(dir, "notebook.lock"))
	ok, err := lock.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("this notebook is already open in another window")
	}
	b, err := openApp(dir, password, setup, uploadDrive)
	if err != nil {
		lock.Unlock()
		return nil, err
	}
	b.unlock = lock.Unlock
	return b, nil
}

// TryOpenRememberedDesktop skips the system store without a local
// unlock record. A missing, locked or stale entry can always fall
// back to the ordinary password form.
func TryOpenRememberedDesktop() (*Book, error) {
	return trySavedDesktop(credentials.Load)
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
	key, err := load(id)
	if err != nil || len(key) == 0 {
		return nil, err
	}
	defer clear(key)
	password, err := devicePassword(dir, key)
	if err != nil {
		return nil, err
	}
	defer clear(password)
	return openDesktop(dir, password, false)
}

func (b *Book) RememberDevice() error {
	return b.rememberDesktop(credentials.Store, credentials.Delete)
}

func (b *Book) rememberDesktop(store func(string, []byte) error, remove func(string) error) error {
	id, key, wrapped, err := b.enrollment()
	if err != nil {
		return err
	}
	defer clear(key)
	if err := store(id, key); err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(b.dir, unlockRecord), wrapped); err != nil {
		_ = remove(id)
		return err
	}
	return nil
}

func (b *Book) ForgetDevice() error {
	return b.forgetDesktop(credentials.Delete)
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
