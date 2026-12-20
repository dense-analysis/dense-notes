//go:build linux && !android

package credentials

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// No installed activation directories or user keyring are visible on
// this temporary bus, even if a developer runs the suite inside Plasma.
func privateBus(t *testing.T) *dbus.Conn {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("needs dbus-daemon")
	}
	config := filepath.Join(t.TempDir(), "bus.conf")
	const xml = `<busconfig>
 <type>session</type><listen>unix:tmpdir=/tmp</listen><auth>EXTERNAL</auth>
 <policy context="default"><allow own="*"/><allow send_destination="*"/><allow receive_sender="*"/></policy>
</busconfig>`
	if err = os.WriteFile(config, []byte(xml), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(daemon, "--nofork", "--print-address=1", "--config-file="+config)
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(pipe).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	t.Setenv("KDE_SESSION_VERSION", "6")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("DESKTOP_SESSION", "")
	t.Setenv("KDE_FULL_SESSION", "")
	return busClient(t)
}

func busClient(t *testing.T) *dbus.Conn {
	t.Helper()
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func claim(t *testing.T, c *dbus.Conn, name string) {
	t.Helper()
	if r, err := c.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(name, r, err)
	}
}

type fakeWallet struct {
	mu                   sync.Mutex
	opens, closes, syncs int
	folder, active       bool
	entries              map[string][]byte
}

const testID = "abababababababababababababababababababababababababababababababab"

func startWallet(t *testing.T, c *dbus.Conn, version, mode string) *fakeWallet {
	t.Helper()
	w := &fakeWallet{entries: map[string][]byte{}}
	check := func(handle int32, folder, id, app string) {
		if handle != 43 || folder != walletFolder || id != testID || app != "Dense Notes" {
			t.Errorf("invalid KWallet access: %d %q %q %q", handle, folder, id, app)
		}
	}
	const name = "Work Wallet"
	methods := map[string]any{
		"isEnabled":     func() (bool, *dbus.Error) { return mode != "disabled", nil },
		"localWallet":   func() (string, *dbus.Error) { return name, nil },
		"networkWallet": func() (string, *dbus.Error) { return name, nil },
		"wallets": func() ([]string, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			if (mode == "empty" || mode == "created") && w.opens == 0 {
				return nil, nil
			}
			return []string{name}, nil
		},
		"open": func(n string, window int64, app string) (int32, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.opens++
			if n != name || window != 0 || app != "Dense Notes" {
				t.Errorf("bad open %q %d %q", n, window, app)
			}
			if mode == "denied" || mode == "created" && w.opens == 1 {
				return -1, nil
			}
			w.active = true
			return 43, nil
		},
		"close": func(h int32, force bool, a string) (int32, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, walletFolder, testID, a)
			if force {
				t.Error("forced wallet closed")
			}
			w.closes++
			w.active = false
			return 0, nil
		},
		"sync": func(h int32, a string) *dbus.Error {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, walletFolder, testID, a)
			w.syncs++
			return nil
		},
		"hasFolder": func(h int32, f, a string) (bool, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, f, testID, a)
			return w.folder, nil
		},
		"createFolder": func(h int32, f, a string) (bool, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, f, testID, a)
			w.folder = true
			return true, nil
		},
		"hasEntry": func(h int32, f, k, a string) (bool, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, f, k, a)
			return w.entries[k] != nil, nil
		},
		"keyDoesNotExist": func(n, f, k string) (bool, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			return n != name || f != walletFolder || w.entries[k] == nil, nil
		},
		"readEntry": func(h int32, f, k, a string) ([]byte, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, f, k, a)
			return bytes.Clone(w.entries[k]), nil
		},
		"writeEntry": func(h int32, f, k string, v []byte, a string) (int32, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, f, k, a)
			if mode == "discard" {
				return 0, nil
			}
			w.entries[k] = v
			return 0, nil
		},
		"removeEntry": func(h int32, f, k, a string) (int32, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			check(h, f, k, a)
			delete(w.entries, k)
			return 0, nil
		},
	}
	if err := c.ExportMethodTable(methods, dbus.ObjectPath("/modules/kwalletd"+version), "org.kde.KWallet"); err != nil {
		t.Fatal(err)
	}
	claim(t, c, "org.kde.kwalletd"+version)
	return w
}

func TestNativeWallet(t *testing.T) {
	for _, version := range []string{"5", "6"} {
		t.Run(version, func(t *testing.T) {
			c := privateBus(t)
			wallet := startWallet(t, c, version, "empty")
			if k, err := Load(testID); err != nil || k != nil {
				t.Fatal("empty wallet read", err)
			}
			if err := Delete(testID); err != nil {
				t.Fatal(err)
			}
			for _, b := range []byte{1, 255} {
				key := bytes.Repeat([]byte{0, b, 10, 32}, 8)
				if err := Store(testID, key); err != nil {
					t.Fatal("native store", err)
				}
				got, err := Load(testID)
				if err != nil || !bytes.Equal(got, key) {
					t.Fatal("binary round trip", err)
				}
			}
			if err := Delete(testID); err != nil {
				t.Fatal("delete", err)
			}
			if k, err := Load(testID); err != nil || k != nil {
				t.Fatal("deleted wallet read", err)
			}
			wallet.mu.Lock()
			defer wallet.mu.Unlock()
			if wallet.opens != 6 || wallet.closes != 6 || wallet.syncs != 3 {
				t.Fatalf("open %d close %d sync %d", wallet.opens, wallet.closes, wallet.syncs)
			}
		})
	}
}

func TestWalletRefusal(t *testing.T) {
	for _, mode := range []string{"otherDesktop", "disabled", "denied", "discard"} {
		t.Run(mode, func(t *testing.T) {
			c := privateBus(t)
			w := startWallet(t, c, "6", mode)
			want, opens := ErrDenied, 1
			switch mode {
			case "disabled":
				opens = 0
			case "otherDesktop":
				t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
				t.Setenv("KDE_SESSION_VERSION", "")
				want, opens = ErrNoService, 0
			case "discard":
				want = errInvalid
			}
			if err := Store(testID, make([]byte, 32)); !errors.Is(err, want) {
				t.Fatalf("got %v want %v", err, want)
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.opens != opens {
				t.Fatalf("opened %d times", w.opens)
			}
		})
	}
}

// KWallet can own both names, or be running beside an independent Secret
// Service. Only a lock on KDE's own service can be resolved through KDE.
func serveSecrets(t *testing.T, c *dbus.Conn, w *fakeWallet, mode string) {
	t.Helper()
	const item = dbus.ObjectPath("/collection/item")
	const path = dbus.ObjectPath("/collection")
	const session = dbus.ObjectPath("/session")
	export := func(p dbus.ObjectPath, iface string, methods map[string]any) {
		t.Helper()
		if err := c.ExportMethodTable(methods, p, iface); err != nil {
			t.Fatal(err)
		}
	}
	value := bytes.Repeat([]byte{9}, 32)
	export(root, api+"Service", map[string]any{
		"SearchItems": func(attrs map[string]string) ([]dbus.ObjectPath, []dbus.ObjectPath, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			if attrs["vault"] != testID || attrs["application"] != "app.densenotes" {
				t.Error("changed Secret Service lookup")
			}
			if mode == "locked" || mode == "existing" || mode == "denied" {
				if mode == "locked" && !w.active {
					return nil, []dbus.ObjectPath{item}, nil
				}
				return []dbus.ObjectPath{item}, nil, nil
			}
			return nil, nil, nil
		},
		"ReadAlias": func(name string) (dbus.ObjectPath, *dbus.Error) {
			if name != "default" {
				t.Error("wrong alias")
			}
			if mode == "missing" {
				return "/", nil
			}
			return path, nil
		},
		"OpenSession": func(algorithm string, input dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
			if mode == "unsupported" {
				return dbus.MakeVariant(""), "/", dbus.NewError("org.freedesktop.DBus.Error.NotSupported", nil)
			}
			return dbus.MakeVariant(""), session, nil
		},
	})
	export(path, "org.freedesktop.DBus.Properties", map[string]any{
		"Get": func(iface, property string) (dbus.Variant, *dbus.Error) {
			if property == "Label" {
				return dbus.MakeVariant("Work Wallet"), nil
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			return dbus.MakeVariant(mode == "stillLocked" || mode == "lockedAlias" && !w.active), nil
		},
	})
	export(item, api+"Item", map[string]any{
		"GetSecret": func(p dbus.ObjectPath) (secret, *dbus.Error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			return secret{Session: p, Value: bytes.Clone(value)}, nil
		},
		"SetSecret": func(v secret) *dbus.Error {
			w.mu.Lock()
			defer w.mu.Unlock()
			if mode == "denied" {
				return dbus.NewError("org.freedesktop.DBus.Error.AccessDenied", nil)
			}
			value = v.Value
			return nil
		},
	})
	claim(t, c, service)
}

func TestWalletAndSecretService(t *testing.T) {
	for _, tc := range []struct {
		mode      string
		sameOwner bool
		want      error
		opens     int
	}{
		{"existing", true, nil, 0},
		{"denied", true, ErrDenied, 0},
		{"locked", true, nil, 2},
		{"locked", false, ErrUnavailable, 0},
		{"lockedAlias", false, ErrUnavailable, 0},
		{"missing", false, nil, 2},
		{"unsupported", false, nil, 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			c := privateBus(t)
			w := startWallet(t, c, "6", "")
			if !tc.sameOwner {
				c = busClient(t)
			}
			serveSecrets(t, c, w, tc.mode)
			key := bytes.Repeat([]byte{11}, 32)
			if err := Store(testID, key); !errors.Is(err, tc.want) || errors.Is(err, ErrNoService) {
				t.Fatalf("store error %v, want %v", err, tc.want)
			}
			if tc.want == nil {
				got, err := Load(testID)
				if err != nil || !bytes.Equal(got, key) {
					t.Fatal("could not reopen", err)
				}
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.opens != tc.opens || w.closes != w.opens {
				t.Fatalf("opened %d times (want %d), closed %d", w.opens, tc.opens, w.closes)
			}
			if tc.sameOwner && len(w.entries) > 0 {
				t.Fatal("replaced pre-existing Secret Service credential")
			}
		})
	}
}

func TestSeparateProviderDoesNotOpenUnrelatedWallet(t *testing.T) {
	c := privateBus(t)
	w := startWallet(t, c, "6", "")
	serveSecrets(t, busClient(t), w, "empty")
	if got, err := Load(testID); err != nil || got != nil {
		t.Fatal("expected no key", err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.opens != 0 {
		t.Fatal("prompted to open an unrelated wallet")
	}
}

func TestWalletAsSecretServiceWithoutDesktopHints(t *testing.T) {
	c := privateBus(t)
	t.Setenv("KDE_SESSION_VERSION", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	w := startWallet(t, c, "6", "")
	serveSecrets(t, c, w, "empty")
	key := bytes.Repeat([]byte{71}, keySize)
	if err := Store(testID, key); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(testID); err != nil || !bytes.Equal(got, key) {
		t.Fatal("could not use the active KDE provider", err)
	}
}

// Since Frameworks 6.14 the Secret Service can already be running while
// the KWallet facade has a different connection or awaits bus activation.
func TestSplitKDEWallet(t *testing.T) {
	for _, mode := range []string{"lockedAlias", "locked", "empty", "existing", "denied"} {
		t.Run(mode, func(t *testing.T) {
			c := privateBus(t)
			w := startWallet(t, c, "6", "")
			backend := busClient(t)
			serveSecrets(t, backend, w, mode)
			claim(t, backend, "org.kde.secretservicecompat")
			key := bytes.Repeat([]byte{91}, keySize)
			err := Store(testID, key)
			if mode == "denied" {
				if !errors.Is(err, ErrDenied) {
					t.Fatal("ignored a refusal on the existing key", err)
				}
			} else {
				if err != nil {
					t.Fatal("could not save", err)
				}
				for range 2 {
					if got, err := Load(testID); err != nil || !bytes.Equal(got, key) {
						t.Fatal("could not reopen", err)
					}
				}
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if mode == "existing" || mode == "denied" {
				if w.opens != 0 {
					t.Fatal("unnecessarily opened the wallet")
				}
			} else if w.opens != 3 || w.closes != 3 {
				t.Fatalf("opened %d and closed %d times", w.opens, w.closes)
			}
		})
	}
}

func TestSplitKDEWalletActivation(t *testing.T) {
	c := privateBus(t)
	serveSecrets(t, c, &fakeWallet{}, "lockedAlias")
	claim(t, c, "org.kde.secretservicecompat")
	// A real desktop provides a .service file for activation. Check the
	// destination selected before kwalletd6 has acquired its name.
	w, shared := (keyring{conn: c, ctx: t.Context()}).wallet()
	if !shared || w == nil || w.obj.Destination() != "org.kde.kwalletd6" || w.obj.Path() != "/modules/kwalletd6" {
		t.Fatal("did not select the activatable wallet facade")
	}
	if err := Store(testID, make([]byte, keySize)); !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNoService) {
		t.Fatal("missing facade treated a locked service as absent", err)
	}
}

func TestSplitKDEWalletCreationAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name, wallet, backend string
		want                  error
		opens                 int
	}{
		{"created and unlocked", "created", "empty", nil, 2},
		{"cancelled creation", "created", "stillLocked", ErrDenied, 1},
		{"cancelled existing", "denied", "empty", ErrDenied, 1},
		{"stale handle after cancellation", "", "stillLocked", ErrDenied, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := privateBus(t)
			w := startWallet(t, c, "6", tc.wallet)
			backend := busClient(t)
			serveSecrets(t, backend, w, tc.backend)
			claim(t, backend, "org.kde.secretservicecompat")
			err := Store(testID, make([]byte, keySize))
			if !errors.Is(err, tc.want) {
				t.Fatalf("store error %v, want %v", err, tc.want)
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.opens != tc.opens || (len(w.entries) == 1) != (tc.want == nil) {
				t.Fatalf("%d open attempts, %d saved entries", w.opens, len(w.entries))
			}
		})
	}
}

func TestStoredWalletKeyWithAnotherSecretService(t *testing.T) {
	for _, mode := range []string{"lockedAlias", "locked"} {
		t.Run(mode, func(t *testing.T) {
			c := privateBus(t)
			w := startWallet(t, c, "6", "")
			key := bytes.Repeat([]byte{83}, keySize)
			if err := Store(testID, key); err != nil {
				t.Fatal(err)
			}
			serveSecrets(t, busClient(t), w, mode)
			got, err := Load(testID)
			if mode == "locked" {
				if got != nil || !errors.Is(err, ErrUnavailable) {
					t.Fatal("bypassed a locked item for this notebook", err)
				}
			} else if err != nil || !bytes.Equal(got, key) {
				t.Fatal("unrelated collection prevented automatic unlock", err)
			}
		})
	}
}

func TestPrivateKDEBackendWithSeparateLockedKeyring(t *testing.T) {
	c := privateBus(t)
	w := startWallet(t, c, "6", "")
	claim(t, busClient(t), "org.kde.secretservicecompat")
	serveSecrets(t, busClient(t), w, "lockedAlias")
	key := bytes.Repeat([]byte{57}, keySize)
	if err := Store(testID, key); err != nil {
		t.Fatal("unrelated default collection prevented KDE enrollment", err)
	}
	if got, err := Load(testID); err != nil || !bytes.Equal(got, key) {
		t.Fatal("could not reopen using the private KDE backend", err)
	}
}
