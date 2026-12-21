//go:build linux && !android

package main

import (
	"bufio"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/driver"
	"github.com/godbus/dbus/v5"
)

func TestPortalPicker(t *testing.T) {
	// Exercise the real signal subscription on an isolated session bus.
	// No test opens a dialog or calls the developer's desktop portal.
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("needs dbus-daemon")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if r, err := conn.RequestName(portalService, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(r, err)
	}

	for _, p := range []pathPicker{chooseZIP, chooseExport, chooseSSHKey, chooseImage} {
		// The receiving side decodes structs into []any. Verify the
		// filter's exact wire signature on the sending side.
		if len(p.extensions) != 0 && p.portalOptions()["filters"].Signature().String() != "a(sa(us))" {
			t.Fatalf("%s has invalid filters", p.title)
		}
		var ctx any = driver.X11WindowContext{WindowHandle: 57}
		parent := "x11:39"
		if p.folder {
			ctx = driver.WaylandWindowContext{WaylandSurface: 42}
			parent = ""
		}
		open := func(id, title string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
			if id != parent || p.title != title || opts["directory"].Value() != p.folder ||
				opts["accept_label"].Value() != p.accept {
				t.Errorf("unexpected picker request %q %q %v", id, title, opts)
			}
			if f, ok := opts["filters"]; ok != (len(p.extensions) > 0) {
				t.Errorf("unexpected picker filters %v", f)
			}
			if _, ok := opts["current_folder"]; ok != p.ssh {
				t.Errorf("wrong initial folder for %q", title)
			}

			// Send a response *before* returning the handle. Signals for
			// other requests must be ignored even if sent on the same bus.
			path := dbus.ObjectPath(portalRoot + "/request/" + opts["handle_token"].Value().(string))
			details := map[string]dbus.Variant{"uris": dbus.MakeVariant([]string{"file:///tmp/A+B%20%23%2520.zip"})}
			status := uint32(0)
			if p.ssh {
				status = 1
			}
			if err := conn.Emit("/other", portalRequest+".Response", uint32(0), map[string]dbus.Variant{}); err != nil {
				return "", dbus.MakeFailedError(err)
			}
			if err := conn.Emit(path, portalRequest+".Response", status, details); err != nil {
				return "", dbus.MakeFailedError(err)
			}
			return path, nil
		}
		err := conn.ExportMethodTable(map[string]any{"OpenFile": open}, portalRoot, "org.freedesktop.portal.FileChooser")
		if err != nil {
			t.Fatal(err)
		}
		want := "/tmp/A+B #%20.zip"
		if p.ssh {
			want = "" // cancel must not trigger a fallback
		}
		done := make(chan struct{})
		p.open(ctx, func(path string, err error) {
			if err != nil || path != want {
				t.Errorf("%s returned %q, %v", p.title, path, err)
			}
			close(done)
		})
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s lost the response signal", p.title)
		}
	}
}

func TestPickerUnavailableAndInvalidSelection(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "missing"))
	if _, err := chooseZIP.portalPath(""); !errors.Is(err, errNoPicker) {
		t.Fatal("missing portal should offer the fallback picker")
	}
	for _, raw := range []string{"", "file://remote/dir", "file:relative", "https://example.org/x", "file:///a%xx", "file:///a?b"} {
		results := map[string]dbus.Variant{"uris": dbus.MakeVariant([]string{raw})}
		if path, err := portalResult([]any{uint32(0), results}); path != "" || !errors.Is(err, errNonlocal) {
			t.Errorf("accepted invalid file URI %q", raw)
		}
	}
	if path, err := portalResult([]any{uint32(2), map[string]dbus.Variant{}}); err != nil || path != "" {
		t.Fatal("Escape in the GTK portal should cancel the picker")
	}
	if _, err := portalResult(nil); err == nil {
		t.Fatal("accepted a malformed picker response")
	}
}
