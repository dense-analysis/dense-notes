//go:build linux && !android

package credentials

import (
	"encoding/json"
	"errors"
	"fmt"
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

func TestCredentialRedaction(t *testing.T) {
	key := []byte("wallet-fixture")
	for _, v := range []any{secret{Value: key}, request{key: key}, credentialOutput{data: key}} {
		if fmt.Sprintf("%#v", v) != "[REDACTED]" || fmt.Sprint(v) != "[REDACTED]" {
			t.Fatal("printed device credential")
		}
		data, err := json.Marshal(v)
		if err != nil || (string(data) != "{}" && string(data) != `"[REDACTED]"`) {
			t.Fatal("serialized device credential")
		}
	}
}
