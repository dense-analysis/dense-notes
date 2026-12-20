//go:build !android

package notebook

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

func OpenDesktop() (*Book, error) {
	dir := os.Getenv("DENSE_NOTES_HOME")
	if dir == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(config, "Dense Notes")
	}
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
	b, err := OpenApp(dir, uploadDrive)
	if err != nil {
		lock.Unlock()
		return nil, err
	}
	b.unlock = lock.Unlock
	return b, nil
}
