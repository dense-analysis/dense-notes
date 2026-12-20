//go:build darwin || windows

package notebook

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"dense.notes/packages/secret"
)

// Only offer existing Google Drive locations. Users with custom roots
// or localized directory names can select the synced folder directly.
func DriveAccounts(ctx context.Context) ([]DriveAccount, error) {
	var paths []string
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		root := filepath.Join(home, "Library", "CloudStorage")
		dirs, _ := os.ReadDir(root)
		for _, dir := range dirs {
			if strings.HasPrefix(dir.Name(), "GoogleDrive-") {
				paths = append(paths, filepath.Join(root, dir.Name(), "My Drive"))
			}
		}
		paths = append(paths, filepath.Join(home, "Google Drive"))
	} else {
		for drive := 'C'; drive <= 'Z'; drive++ {
			paths = append(paths, string(drive)+":\\My Drive")
		}
	}
	var out []DriveAccount
	for _, path := range paths {
		if ctx.Err() != nil {
			break
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			out = append(out, DriveAccount{Label: path, Target: "folder:" + path})
		}
	}
	return out, nil
}

func driveToken(context.Context, string) (*secret.SecretString, error) {
	return nil, errors.New("choose your Google Drive folder on this computer")
}
