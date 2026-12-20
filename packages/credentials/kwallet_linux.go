//go:build linux && !android

package credentials

import (
	"bytes"
	"os"
	"slices"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	walletAPI    = "org.kde.KWallet."
	walletApp    = "Dense Notes"
	walletFolder = "Dense Notes"
)

func kdeSession() bool {
	for desk := range strings.SplitSeq(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(desk, "KDE") {
			return true
		}
	}
	switch os.Getenv("KDE_SESSION_VERSION") {
	case "5", "6":
		return true
	}
	return os.Getenv("KDE_FULL_SESSION") == "true" || strings.HasPrefix(strings.ToLower(os.Getenv("DESKTOP_SESSION")), "plasma")
}

func walletVersions() [2]string {
	if os.Getenv("KDE_SESSION_VERSION") == "5" {
		return [2]string{"5", "6"}
	}
	return [2]string{"6", "5"}
}

func (s keyring) owner(name string) string {
	var owner string
	if s.invoke(s.conn.BusObject(), "org.freedesktop.DBus.GetNameOwner", name).Store(&owner) != nil {
		return ""
	}
	return owner
}

type wallet struct {
	bus    keyring
	obj    dbus.BusObject
	handle int32
}

func (w *wallet) call(method string, args ...any) *dbus.Call {
	return w.bus.invoke(w.obj, walletAPI+method, args...)
}

// Query existing owners without auto-starting either daemon. KDE 6 may
// own both names. Only KDE sessions may activate a daemon on first use.
func (s keyring) wallet() (*wallet, bool) {
	secretOwner := s.owner(service)
	var current *wallet
	for _, v := range walletVersions() {
		owner := s.owner("org.kde.kwalletd" + v)
		if owner == "" {
			continue
		}
		w := &wallet{bus: s, obj: s.conn.Object(owner, dbus.ObjectPath("/modules/kwalletd"+v))}
		if owner == secretOwner {
			return w, true
		}
		if current == nil {
			current = w
		}
	}
	return current, false
}

type walletRoute uint8

const (
	nativeWallet walletRoute = iota
	sharedService
	lockedWalletService
	existingKey
)

// Preserve existing Secret Service entries. KDE can publish that service
// itself, hide entries while locked, or have only the native interface.
func (r *request) run(s keyring) error {
	items, err := s.items(r.id)
	if err == nil && len(items) > 0 {
		if err = r.secret(s, items); err != errUnsupported {
			return err
		}
	}
	// A launcher can omit Plasma's environment variables. The bus still
	// identifies KWallet when it provides the current Secret Service.
	w, owns := s.wallet()
	if err == errLocked {
		if !owns {
			return errUnavailable
		}
		return r.useWallet(w, lockedWalletService)
	}
	if !owns && !kdeSession() {
		if err == nil {
			err = r.secret(s, items)
		}
		if err == errUnsupported {
			return errUnavailable
		}
		return err
	}
	if err == nil {
		if owns {
			return r.useWallet(w, sharedService)
		}
		// An existing native credential can predate a change to another
		// provider. Check it before consulting the new provider's default
		// collection, which may itself be locked. A locked matching item
		// has already stopped the lookup above.
		if r.op != writeKey && w != nil {
			if err := r.useWallet(w, existingKey); err != nil || r.key != nil || r.op == removeKey {
				return err
			}
			err = r.secret(s, items)
			if err == ErrNoService || err == errUnsupported {
				return nil // Neither provider has this key.
			}
			return err
		}
		err = r.secret(s, items)
	}
	if err != ErrNoService && err != errUnsupported {
		return err
	}
	if w != nil {
		return r.useWallet(w, nativeWallet)
	}
	for _, v := range walletVersions() {
		w = &wallet{bus: s, obj: s.conn.Object("org.kde.kwalletd"+v, dbus.ObjectPath("/modules/kwalletd"+v))}
		if e := r.useWallet(w, nativeWallet); e != ErrNoService {
			return e
		}
	}
	if err == errUnsupported {
		return errUnavailable
	}
	return ErrNoService
}

func (r *request) useWallet(w *wallet, route walletRoute) error {
	var enabled bool
	if err := w.call("isEnabled").Store(&enabled); err != nil {
		if reason := serviceError(err); reason == ErrNoService || reason == ErrDenied {
			return reason
		}
		return errUnavailable
	}
	if !enabled {
		return ErrDenied
	}
	// Secret Service defaults to the network wallet when KDE keeps local
	// credentials and network credentials in separate wallets.
	method := "localWallet"
	if route == lockedWalletService {
		method = "networkWallet"
	}
	var name string
	if err := w.call(method).Store(&name); err != nil || name == "" {
		return transferError(err)
	}
	var names []string
	if err := w.call("wallets").Store(&names); err != nil {
		return transferError(err)
	}
	if !slices.Contains(names, name) {
		if route == lockedWalletService {
			return ErrDenied
		}
		if r.op != writeKey {
			return nil
		}
	}
	if route == existingKey {
		var absent bool
		if err := w.call("keyDoesNotExist", name, walletFolder, r.id).Store(&absent); err != nil {
			return transferError(err)
		}
		if absent {
			return nil
		}
	}
	// The daemon owns the setup/unlock and application authorization dialogs.
	// A zero native window ID works without an X11 window on Wayland.
	if w.call("open", name, int64(0), walletApp).Store(&w.handle) != nil || w.handle < 0 {
		return ErrDenied
	}
	defer w.call("close", w.handle, false, walletApp)
	if route == lockedWalletService || route == sharedService {
		items, err := w.bus.items(r.id)
		if err == ErrNoService {
			return errUnavailable
		}
		if err == errLocked || route == lockedWalletService && err == nil && len(items) == 0 {
			return ErrDenied
		}
		if err == nil && len(items) > 0 {
			if err = r.secret(w.bus, items); err != errUnsupported {
				return err
			}
		} else if err != nil && err != errUnsupported {
			return err
		}
	}
	return r.entry(w)
}

func (w *wallet) read(id string) ([]byte, error) {
	var key []byte
	if w.call("readEntry", w.handle, walletFolder, id, walletApp).Store(&key) != nil {
		return nil, ErrDenied
	}
	if len(key) != keySize {
		clear(key)
		return nil, errInvalid
	}
	return key, nil
}

func (r *request) entry(w *wallet) error {
	var exists bool
	if w.call("hasFolder", w.handle, walletFolder, walletApp).Store(&exists) != nil {
		return ErrDenied
	}
	if !exists {
		if r.op != writeKey {
			return nil
		}
		if w.call("createFolder", w.handle, walletFolder, walletApp).Store(&exists) != nil || !exists {
			return ErrDenied
		}
	}
	var rc int32
	if r.op == writeKey {
		if w.call("writeEntry", w.handle, walletFolder, r.id, r.key, walletApp).Store(&rc) != nil || rc != 0 {
			return ErrDenied
		}
	} else {
		if w.call("hasEntry", w.handle, walletFolder, r.id, walletApp).Store(&exists) != nil {
			return ErrDenied
		}
		if !exists {
			return nil
		}
		if r.op == readKey {
			var err error
			r.key, err = w.read(r.id)
			return err
		}
		if w.call("removeEntry", w.handle, walletFolder, r.id, walletApp).Store(&rc) != nil || rc != 0 {
			return ErrDenied
		}
	}
	if w.call("sync", w.handle, walletApp).Err != nil {
		return ErrDenied
	}
	if r.op == writeKey {
		saved, err := w.read(r.id)
		defer clear(saved)
		if err != nil {
			return err
		}
		if !bytes.Equal(saved, r.key) {
			return errInvalid
		}
	}
	return nil
}
