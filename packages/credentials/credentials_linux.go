//go:build linux && !android

package credentials

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	service = "org.freedesktop.secrets"
	root    = dbus.ObjectPath("/org/freedesktop/secrets")
	api     = "org.freedesktop.Secret."
)

// The Secret Service plain transfer format is confined to a local Unix
// session bus. Never send a device key over a TCP connection.
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// D-Bus requires the exact (oayays) tuple. Keep byte slices confined to
// the transport and redact both the request and the wire value.
func (secret) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, "[REDACTED]") }
func (secret) MarshalText() ([]byte, error) { return []byte("[REDACTED]"), nil }
func (request) Format(f fmt.State, _ rune)  { _, _ = io.WriteString(f, "[REDACTED]") }

type keyring struct {
	conn *dbus.Conn
	ctx  context.Context
}

func (s keyring) call(path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	return s.invoke(s.conn.Object(service, path), api+method, args...)
}

func (s keyring) invoke(obj dbus.BusObject, method string, args ...any) *dbus.Call {
	timeout := 5 * time.Second
	if method == walletAPI+"open" {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	return obj.CallWithContext(ctx, method, 0, args...)
}

// Each operation has a private connection. Keep a wallet handle and any
// Secret Service transfer session on that connection until the operation ends.
func withKeyring(fn func(keyring) error) error {
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if dir := os.Getenv("XDG_RUNTIME_DIR"); address == "" && filepath.IsAbs(dir) {
		address = "unix:path=" + dbus.EscapeBusAddressValue(filepath.Join(dir, "bus"))
	}
	if address == "" {
		return ErrNoService
	}
	if !strings.HasPrefix(address, "unix:") || strings.Contains(address, ";") {
		return errUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute+15*time.Second)
	defer cancel()
	conn, err := dbus.Connect(address, dbus.WithContext(ctx))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoService
	}
	if err != nil {
		return errUnavailable
	}
	defer conn.Close()
	return fn(keyring{conn, ctx})
}

func attributes(id string) map[string]string {
	return map[string]string{"application": "app.densenotes", "vault": id}
}

var (
	errLocked      = errors.New("locked secret service item")
	errUnsupported = errors.New("unsupported secret service method")
)

func serviceError(err error) error {
	var remote dbus.Error
	if errors.As(err, &remote) {
		switch remote.Name {
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner":
			return ErrNoService
		case "org.freedesktop.DBus.Error.NotSupported", "org.freedesktop.Secret.Error.NotSupported", "org.freedesktop.DBus.Error.UnknownInterface", "org.freedesktop.DBus.Error.UnknownMethod":
			return errUnsupported
		case "org.freedesktop.DBus.Error.AccessDenied", "org.freedesktop.DBus.Error.AuthFailed":
			return ErrDenied
		case "org.freedesktop.Secret.Error.IsLocked":
			return errLocked
		}
	}
	return errUnavailable
}

// Once a transfer has started, a provider failure cannot authorize a
// second provider. Propagate explicit refusals to suppress automatic retry.
func transferError(err error) error {
	if serviceError(err) == ErrDenied {
		return ErrDenied
	}
	return errUnavailable
}

func (s keyring) items(id string) ([]dbus.ObjectPath, error) {
	var found, locked []dbus.ObjectPath
	err := s.call(root, "Service.SearchItems", attributes(id)).Store(&found, &locked)
	if err != nil {
		return nil, serviceError(err)
	}
	if len(locked) != 0 {
		return nil, errLocked
	}
	return found, nil
}

// The default collection can be locked even before the first Dense Notes
// entry exists. A missing alias permits a fallback, a locked alias does not.
func (s keyring) collection() (dbus.ObjectPath, error) {
	var path dbus.ObjectPath
	err := s.call(root, "Service.ReadAlias", "default").Store(&path)
	if err == nil && path == "/" {
		return "", ErrNoService
	}
	if err != nil {
		if serviceError(err) == errUnsupported {
			return "", errUnsupported
		}
		return "", transferError(err)
	}
	if !path.IsValid() {
		return "", errUnavailable
	}
	var property dbus.Variant
	err = s.invoke(s.conn.Object(service, path), "org.freedesktop.DBus.Properties.Get", api+"Collection", "Locked").Store(&property)
	locked, ok := property.Value().(bool)
	if err != nil || !ok || locked {
		return "", transferError(err)
	}
	return path, nil
}

func (s keyring) session() (dbus.ObjectPath, error) {
	var output dbus.Variant
	var path dbus.ObjectPath
	err := s.call(root, "Service.OpenSession", "plain", dbus.MakeVariant("")).Store(&output, &path)
	if err != nil {
		if serviceError(err) == errUnsupported {
			return "", errUnsupported
		}
		return "", transferError(err)
	}
	if path == "/" || !path.IsValid() {
		return "", errUnavailable
	}
	return path, nil
}

type operation uint8

const (
	readKey operation = iota
	writeKey
	removeKey
)

type request struct {
	op  operation
	id  string
	key []byte
}

func load(id string) ([]byte, error) {
	r := request{op: readKey, id: id}
	if err := withKeyring(r.run); err != nil {
		clear(r.key)
		return nil, err
	}
	return r.key, nil
}

func store(id string, key []byte) error {
	r := request{op: writeKey, id: id, key: key}
	return withKeyring(r.run)
}

func remove(id string) error {
	r := request{op: removeKey, id: id}
	return withKeyring(r.run)
}

func (r *request) secret(s keyring, items []dbus.ObjectPath) error {
	if r.op == removeKey {
		for _, path := range items {
			var prompt dbus.ObjectPath
			if err := s.call(path, "Item.Delete").Store(&prompt); err != nil || prompt != "/" {
				return transferError(err)
			}
		}
		return nil
	}
	var collection dbus.ObjectPath
	if len(items) == 0 {
		var err error
		collection, err = s.collection()
		if err != nil || r.op == readKey {
			return err
		}
	}
	session, err := s.session()
	if err != nil {
		return err
	}
	if r.op == readKey {
		var value secret
		if err = s.call(items[0], "Item.GetSecret", session).Store(&value); err != nil {
			clear(value.Value)
			return transferError(err)
		}
		if value.Session != session || len(value.Parameters) != 0 || len(value.Value) != keySize {
			clear(value.Value)
			return errInvalid
		}
		r.key = value.Value
		return nil
	}
	value := secret{Session: session, Value: r.key, ContentType: "application/octet-stream"}
	if len(items) != 0 {
		if err := s.call(items[0], "Item.SetSecret", value).Err; err != nil {
			return transferError(err)
		}
		return nil
	}
	props := map[string]dbus.Variant{
		api + "Item.Label":      dbus.MakeVariant("Dense Notes"),
		api + "Item.Attributes": dbus.MakeVariant(attributes(r.id)),
	}
	var item, prompt dbus.ObjectPath
	err = s.call(collection, "Collection.CreateItem", props, value, true).Store(&item, &prompt)
	if err != nil || item == "/" || !item.IsValid() || prompt != "/" {
		return transferError(err)
	}
	return nil
}
