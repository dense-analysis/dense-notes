//go:build !android

package notebook

import (
	"context"
	"errors"
	"fmt"
	"github.com/gofrs/flock"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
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

func uploadDrive(target, path string) error {
	if !driveName.MatchString(target) {
		return errors.New("invalid Drive remote")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rclone := "rclone"
	// Finder launches apps with a restricted PATH.
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath(rclone); err != nil {
			for _, path := range []string{"/opt/homebrew/bin/rclone", "/usr/local/bin/rclone"} {
				if _, err = exec.LookPath(path); err == nil {
					rclone = path
					break
				}
			}
		}
	}
	list, err := exec.CommandContext(ctx, rclone, "listremotes", "--long").Output()
	if err != nil {
		return fmt.Errorf("list rclone remotes: %w", err)
	}
	for line := range strings.Lines(string(list)) {
		name, kind, ok := strings.Cut(line, ":")
		if ok && name == target && strings.TrimSpace(kind) == "drive" {
			// Only ever send one file to Drive. Never mount it, import it or propagate deletes.
			dest := target + ":Dense Notes/" + time.Now().Format("2006-01-02") + ".zip"
			cmd := exec.CommandContext(ctx, rclone, "copyto", "--retries", "1", "--low-level-retries", "1", "--no-traverse", path, dest)
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("rclone upload to %q: %w", target, err)
			}
			return nil
		}
	}
	return fmt.Errorf("no Google Drive remote named %q in rclone", target)
}
