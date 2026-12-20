//go:build linux && !android

package notebook

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// Exercise the actual OS account lookup and access token calls on an
// isolated bus. The test never requests a token from the user's session.
func TestOnlineAccounts(t *testing.T) {
	if os.Getenv("DENSE_TEST_BUS") != "child" {
		runner, err := exec.LookPath("dbus-run-session")
		if err != nil {
			t.Skip("requires dbus-run-session")
		}
		cmd := exec.CommandContext(t.Context(), runner, "--", os.Args[0], "-test.run=^TestOnlineAccounts$", "-test.v")
		cmd.Env = append(os.Environ(), "DENSE_TEST_BUS=child")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated sign-in test failed %v\n%s", err, out)
		}
		return
	}
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	got, err := c.RequestName(goa, dbus.NameFlagDoNotQueue)
	if err != nil || got != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("cannot claim mock name", got, err)
	}
	accounts := onlineAccounts{}
	add := func(id, provider string, disabled bool) dbus.ObjectPath {
		path := goaRoot + "/Accounts/" + dbus.ObjectPath(id)
		accounts[path] = map[string]map[string]dbus.Variant{
			goa + ".Account": {
				"Id":                   dbus.MakeVariant(id),
				"PresentationIdentity": dbus.MakeVariant(id + "@example.org"),
				"ProviderType":         dbus.MakeVariant(provider),
				"FilesDisabled":        dbus.MakeVariant(disabled),
			},
			goa + ".Files":       {},
			goa + ".OAuth2Based": {},
		}
		return path
	}
	selected := add("work", "google", false)
	add("off", "google", true)
	add("other", "msgraph", false)
	delete(accounts[add("mail", "google", false)], goa+".Files")
	if err := c.ExportMethodTable(map[string]any{
		"GetManagedObjects": func() (onlineAccounts, *dbus.Error) { return accounts, nil },
	}, goaRoot, "org.freedesktop.DBus.ObjectManager"); err != nil {
		t.Fatal(err)
	}
	if err := c.ExportMethodTable(map[string]any{
		"GetAccessToken": func() (string, int32, *dbus.Error) { return "fixture-only", 3600, nil },
	}, selected, goa+".OAuth2Based"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	result, err := DriveAccounts(ctx)
	if err != nil || !reflect.DeepEqual(result, []DriveAccount{{Label: "work@example.org", Target: "google-drive:work"}}) {
		t.Fatalf("accounts %v %v", result, err)
	}
	tok, err := driveToken(ctx, "work")
	if err != nil {
		t.Fatal("token lookup failed", err)
	}
	defer tok.Destroy()
	if err := tok.WithBytes(func(raw []byte) error {
		if !bytes.Equal(raw, []byte("fixture-only")) {
			t.Error("incorrect token")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := driveToken(ctx, "off"); err == nil {
		t.Error("accepted disabled account")
	}
}
