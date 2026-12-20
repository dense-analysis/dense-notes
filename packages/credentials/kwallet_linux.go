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
	kdeSecrets   = "org.kde.secretservicecompat"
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
	bus     keyring
	obj     dbus.BusObject
	handle  int32
	backend string
}

func (w *wallet) call(method string, args ...any) *dbus.Call {
	return w.bus.invoke(w.obj, walletAPI+method, args...)
}

// Check ownership without activating a provider. In Frameworks 6.14+
// ksecretd owns both Secret Service names. The native API lives in a
// separate, bus-activated kwalletd6, which may not be running yet.
func (s keyring) wallet() (*wallet, bool) {
	secretOwner := s.owner(service)
	if backend := s.owner(kdeSecrets); backend != "" && (backend == secretOwner || kdeSession()) {
		return &wallet{
			bus: s, obj: s.conn.Object("org.kde.kwalletd6", "/modules/kwalletd6"),
			backend: backend,
		}, backend == secretOwner
	}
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
		// On Plasma, ksecretd can run privately alongside another
		// provider. Its unrelated default collection need not be unlocked
		// to use the local KDE wallet.
		if w != nil && w.backend != "" {
			return r.useWallet(w, nativeWallet)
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
		// An absent facade does not make a running Secret Service absent.
		if reason := serviceError(err); reason == ErrDenied || reason == ErrNoService && route == nativeWallet && w.backend == "" {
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
	existed := slices.Contains(names, name)
	if !existed {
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
	open := func() bool {
		return w.call("open", name, int64(0), walletApp).Store(&w.handle) == nil
	}
	if !open() {
		return ErrDenied
	}
	// With the split service a newly created wallet can already be
	// unlocked before the facade sees it. Never retry a refusal.
	if w.handle < 0 {
		if existed || !w.justCreated(name) || !open() || w.handle < 0 {
			return ErrDenied
		}
	}
	defer w.call("close", w.handle, false, walletApp)
	// A cached handle can also outlive a lock. In particular a cancelled
	// prompt must not be mistaken for a damaged key and trigger a write.
	if locked, known := w.defaultLocked(name); known && locked {
		return ErrDenied
	}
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

func (w *wallet) justCreated(name string) bool {
	locked, known := w.defaultLocked(name)
	return known && !locked
}

// Consult the active KDE backend only. A third-party keyring can expose
// an unrelated default collection, even with the same wallet name.
func (w *wallet) defaultLocked(name string) (bool, bool) {
	owner := w.backend
	if owner == "" {
		// The native open call may itself have activated ksecretd.
		owner = w.bus.owner(kdeSecrets)
	}
	if owner == "" {
		return false, false
	}
	var path dbus.ObjectPath
	service := w.bus.conn.Object(owner, root)
	if w.bus.invoke(service, api+"Service.ReadAlias", "default").Store(&path) != nil || !path.IsValid() || path == "/" {
		return false, false
	}
	collection := w.bus.conn.Object(owner, path)
	get := func(property string) any {
		var v dbus.Variant
		err := w.bus.invoke(collection, "org.freedesktop.DBus.Properties.Get", api+"Collection", property).Store(&v)
		if err != nil {
			return nil
		}
		return v.Value()
	}
	if get("Label") != name {
		return false, false
	}
	locked, ok := get("Locked").(bool)
	return locked, ok
}

func (w *wallet) read(id string) ([]byte, error) {
	var key []byte
	if w.call("readEntry", w.handle, walletFolder, id, walletApp).Store(&key) != nil {
		clear(key)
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
