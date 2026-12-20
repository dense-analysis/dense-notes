//go:build linux && !android

package notebook

import (
	"context"
	"errors"
	"sort"

	"dense.notes/packages/secret"
	"github.com/godbus/dbus/v5"
)

const goa = "org.gnome.OnlineAccounts"
const goaRoot = dbus.ObjectPath("/org/gnome/OnlineAccounts")

type onlineAccounts map[dbus.ObjectPath]map[string]map[string]dbus.Variant

func managedAccounts(ctx context.Context, conn *dbus.Conn) (map[dbus.ObjectPath]DriveAccount, error) {
	var objects onlineAccounts
	err := conn.Object(goa, goaRoot).CallWithContext(ctx, "org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&objects)
	if err != nil {
		return nil, errors.New("No Google account with file access found.")
	}
	// Keep only account labels and IDs, discarding all other D-Bus properties.
	return objects.drives(), nil
}

func (objects onlineAccounts) drives() map[dbus.ObjectPath]DriveAccount {
	out := make(map[dbus.ObjectPath]DriveAccount)
	for path, ifaces := range objects {
		props := ifaces[goa+".Account"]
		_, files := ifaces[goa+".Files"]
		_, oauth := ifaces[goa+".OAuth2Based"]
		if props["ProviderType"].Value() != "google" || !files || !oauth || props["FilesDisabled"].Value() == true {
			continue
		}
		label, _ := props["PresentationIdentity"].Value().(string)
		id, _ := props["Id"].Value().(string)
		if id == "" || label == "" {
			continue
		}
		out[path] = DriveAccount{Label: label, Target: "google-drive:" + id}
	}
	return out
}

// DriveAccounts lists Google accounts enabled for file access. Only ask
// the OS for a short-lived token when a chosen account needs an upload.
func DriveAccounts(ctx context.Context) ([]DriveAccount, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, errors.New("Online Accounts is unavailable on this desktop")
	}
	accounts, err := managedAccounts(ctx, conn)
	if err != nil {
		return nil, err
	}
	var result []DriveAccount
	for _, account := range accounts {
		result = append(result, account)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Label < result[j].Label })
	return result, nil
}

func driveToken(ctx context.Context, id string) (*secret.SecretString, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, errors.New("Online Accounts is unavailable")
	}
	accounts, err := managedAccounts(ctx, conn)
	if err != nil {
		return nil, err
	}
	for path, account := range accounts {
		if account.Target != "google-drive:"+id {
			continue
		}
		// Ask godbus to convert its string directly to a wipeable buffer.
		var token []byte
		var expires int32
		if err := conn.Object(goa, path).CallWithContext(ctx, goa+".OAuth2Based.GetAccessToken", 0).Store(&token, &expires); err != nil {
			clear(token)
			return nil, errors.New("sign in again in Online Accounts and enable Files")
		}
		return secret.Take(token), nil
	}
	return nil, errors.New("reconnect your Google account and enable Files in Online Accounts")
}
