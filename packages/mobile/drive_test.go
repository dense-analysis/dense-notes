package mobile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUploadDriveDoesNotSendExports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.zip")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	token := []byte("test")
	err := UploadDrive(path, token)
	if err == nil || err.Error() != "invalid backup file" || !bytes.Equal(token, make([]byte, len(token))) {
		t.Fatal("did not refuse export and clear input")
	}
}
