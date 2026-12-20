//go:build linux && !android

package credentials

import (
	"context"
	"errors"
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

type keyring struct {
	conn *dbus.Conn
	ctx  context.Context
}

func (s keyring) call(path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	return s.conn.Object(service, path).CallWithContext(s.ctx, api+method, 0, args...)
}

// Each operation has a private connection. Closing it also closes any
// transfer session. Never wait for an interactive unlock or create a new
// keyring if the desktop has no default collection.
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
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

func (s keyring) items(id string) ([]dbus.ObjectPath, error) {
	var found, locked []dbus.ObjectPath
	err := s.call(root, "Service.SearchItems", attributes(id)).Store(&found, &locked)
	var unavailable dbus.Error
	if errors.As(err, &unavailable) && (unavailable.Name == "org.freedesktop.DBus.Error.ServiceUnknown" ||
		unavailable.Name == "org.freedesktop.DBus.Error.NameHasNoOwner") {
		return nil, ErrNoService
	}
	if err != nil || len(locked) != 0 {
		return nil, errUnavailable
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
	if err != nil || !path.IsValid() {
		return "", errUnavailable
	}
	var property dbus.Variant
	err = s.conn.Object(service, path).CallWithContext(s.ctx, "org.freedesktop.DBus.Properties.Get", 0, api+"Collection", "Locked").Store(&property)
	locked, ok := property.Value().(bool)
	if err != nil || !ok || locked {
		return "", errUnavailable
	}
	return path, nil
}

func (s keyring) session() (dbus.ObjectPath, error) {
	var output dbus.Variant
	var path dbus.ObjectPath
	err := s.call(root, "Service.OpenSession", "plain", dbus.MakeVariant("")).Store(&output, &path)
	if err != nil || path == "/" || !path.IsValid() {
		return "", errUnavailable
	}
	return path, nil
}

func load(id string) ([]byte, error) {
	var key []byte
	err := withKeyring(func(s keyring) error {
		items, err := s.items(id)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			_, err = s.collection()
			return err
		}
		session, err := s.session()
		if err != nil {
			return err
		}
		var value secret
		if err = s.call(items[0], "Item.GetSecret", session).Store(&value); err != nil {
			return errUnavailable
		}
		if value.Session != session || len(value.Parameters) != 0 || len(value.Value) != keySize {
			clear(value.Value)
			return errInvalid
		}
		key = value.Value
		return nil
	})
	return key, err
}

func store(id string, key []byte) error {
	return withKeyring(func(s keyring) error {
		items, err := s.items(id)
		if err != nil {
			return err
		}
		var collection dbus.ObjectPath
		if len(items) == 0 {
			collection, err = s.collection()
			if err != nil {
				return err
			}
		}
		session, err := s.session()
		if err != nil {
			return err
		}
		value := secret{Session: session, Value: key, ContentType: "application/octet-stream"}
		// Update the original item even if the user changed the default
		// collection since the last launch.
		if len(items) != 0 {
			if err := s.call(items[0], "Item.SetSecret", value).Err; err != nil {
				return errUnavailable
			}
			return nil
		}
		props := map[string]dbus.Variant{
			api + "Item.Label":      dbus.MakeVariant("Dense Notes"),
			api + "Item.Attributes": dbus.MakeVariant(attributes(id)),
		}
		var item, prompt dbus.ObjectPath
		err = s.call(collection, "Collection.CreateItem", props, value, true).Store(&item, &prompt)
		if err != nil || item == "/" || !item.IsValid() || prompt != "/" {
			return errUnavailable
		}
		return nil
	})
}

func remove(id string) error {
	return withKeyring(func(s keyring) error {
		items, err := s.items(id)
		if err != nil {
			return err
		}
		for _, path := range items {
			var prompt dbus.ObjectPath
			if err := s.call(path, "Item.Delete").Store(&prompt); err != nil || prompt != "/" {
				return errUnavailable
			}
		}
		return nil
	})
}
