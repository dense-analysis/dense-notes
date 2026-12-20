//go:build linux && !android

package credentials

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnavailableSessionBus(t *testing.T) {
	id := strings.Repeat("0", 64)
	path := "unix:path=" + filepath.Join(t.TempDir(), "missing")
	for _, address := range []string{path, "tcp:host=invalid", path + ";tcp:host=invalid"} {
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
		if key, err := Load(id); !errors.Is(err, errUnavailable) || key != nil {
			t.Fatal("unavailable store reported a successful read")
		}
		if !errors.Is(Store(id, make([]byte, keySize)), errUnavailable) || !errors.Is(Delete(id), errUnavailable) {
			t.Fatal("unavailable store reported a successful write")
		}
	}
}
