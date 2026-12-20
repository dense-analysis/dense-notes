//go:build linux && !android

package credentials

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestMissingAndUnsupportedBus(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, address := range []string{"", "unix:path=" + filepath.Join(t.TempDir(), "absent")} {
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
		t.Setenv("XDG_RUNTIME_DIR", "")
		if _, err := Load(id); !errors.Is(err, ErrNoService) {
			t.Fatal("missing service was not distinguished from locked", err)
		}
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "tcp:host=unsupported")
	if _, err := Load(id); !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNoService) {
		t.Fatalf("invalid connection allowed fallback: %v", err)
	}
}

func TestCredentialPipes(t *testing.T) {
	id := strings.Repeat("a", 64)
	input := bytes.Repeat([]byte{0xff, 0, 13, 10}, 8)
	dir := t.TempDir()
	helper := filepath.Join(dir, "systemd-creds")
	t.Setenv("PATH", dir)
	t.Setenv("DENSE_TEST_SECRET", "must not be inherited")
	run := func(body string, seal bool) ([]byte, error) {
		t.Helper()
		if err := os.WriteFile(helper, []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		return runCredential(ctx, helper, id, input, seal)
	}
	result, err := run(`test "$#" -eq 8
test "$*" = "--user --with-key=host --name=app.densenotes.`+id+` --newline=no --no-pager encrypt - -"
test -z "${DENSE_TEST_SECRET:-}"
test "$(/usr/bin/wc -c)" -eq 32
printf 'sealed device credential from the test provider'
`, true)
	if err != nil || !bytes.HasPrefix(result, []byte("sealed")) {
		t.Fatal("invalid command or private pipes", err)
	}
	for _, bad := range []string{"exit 1", "printf 'short'", "/usr/bin/head -c 100000 /dev/zero"} {
		if data, err := run(bad, false); err == nil || data != nil {
			t.Fatal("accepted invalid output", bad)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexec /usr/bin/sleep 60"), 0700); err != nil {
		t.Fatal(err)
	}
	if data, err := runCredential(ctx, helper, id, input, false); !errors.Is(err, ErrUnavailable) || data != nil {
		t.Fatal("failed to stop a blocked credential helper", err)
	}
}

func TestSystemdCredentialRoundTrip(t *testing.T) {
	if os.Getenv("DENSE_TEST_SYSTEMD_CREDENTIALS") != "1" {
		t.Skip("requires an isolated systemd credential store")
	}
	id := strings.Repeat("f", 64)
	key := make([]byte, keySize)
	rand.Read(key)
	key[0], key[31] = 0, 10
	data, err := UserCredential(id, key, true)
	if err != nil || bytes.Contains(data, key) {
		t.Fatal("could not seal the device key", err)
	}
	opened, err := UserCredential(id, data, false)
	if err != nil || !bytes.Equal(opened, key) {
		t.Fatal("failed to open the device key", err)
	}
	if bad, err := UserCredential(strings.Repeat("a", 64), data, false); err == nil || bad != nil {
		t.Fatal("different notebook could open the device key")
	}
}

type lockedService struct{}

func (lockedService) SearchItems(map[string]string) ([]dbus.ObjectPath, []dbus.ObjectPath, *dbus.Error) {
	return nil, nil, nil
}

func (lockedService) ReadAlias(string) (dbus.ObjectPath, *dbus.Error) {
	return "/mock", nil
}

func (lockedService) Get(string, string) (dbus.Variant, *dbus.Error) {
	return dbus.MakeVariant(true), nil
}

func TestAbsentAndLockedSecretService(t *testing.T) {
	if os.Getenv("DENSE_TEST_PRIVATE_BUS") != "1" {
		t.Skip("requires a disposable DBus session without a secret service")
	}
	id := strings.Repeat("c", 64)
	if _, err := Load(id); !errors.Is(err, ErrNoService) {
		t.Fatal("expected missing Secret Service", err)
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Export(lockedService{}, root, api+"Service"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Export(lockedService{}, "/mock", "org.freedesktop.DBus.Properties"); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(service, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("isolated service did not start", reply, err)
	}
	_, loadErr := Load(id)
	for _, err := range []error{loadErr, Store(id, make([]byte, keySize))} {
		if !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNoService) {
			t.Fatal("locked service allowed fallback", err)
		}
	}
}
