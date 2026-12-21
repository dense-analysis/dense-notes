package mobile

import (
	"errors"
	"os"
	"path/filepath"

	"dense.notes/packages/notebook"
	"dense.notes/packages/secret"
)

// UploadDrive handles only the private, encrypted snapshot created by
// Book.backup. Do not route a user-chosen plaintext export to Google.
func UploadDrive(path string, token []byte) error {
	access := secret.Take(token)
	defer access.Destroy()
	match, _ := filepath.Match(".backup-*.zip", filepath.Base(path))
	if info, err := os.Lstat(path); !match || err != nil || !info.Mode().IsRegular() {
		return errors.New("invalid backup file")
	}
	return notebook.UploadDriveBackup(path, access)
}
