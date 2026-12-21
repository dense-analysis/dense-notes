//go:build linux && !android

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2/driver"
	"github.com/godbus/dbus/v5"
)

func (p pathPicker) open(parent any, done func(string, error)) {
	// A wl_surface pointer isn't an exported xdg-foreign handle. The
	// portal accepts an empty parent in that case.
	id := ""
	if x, ok := parent.(driver.X11WindowContext); ok && x.WindowHandle != 0 {
		id = fmt.Sprintf("x11:%x", x.WindowHandle)
	}
	go func() { done(p.portalPath(id)) }()
}

func (p pathPicker) portalOptions() map[string]dbus.Variant {
	opts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant("dense_" + rand.Text()),
		"accept_label": dbus.MakeVariant(p.accept),
		"directory":    dbus.MakeVariant(p.folder),
	}
	if p.ssh {
		if home, err := os.UserHomeDir(); err == nil {
			opts["current_folder"] = dbus.MakeVariant([]byte(filepath.Join(home, ".ssh") + "\x00"))
		}
	}
	if len(p.extensions) > 0 {
		// Portal filters have signature a(sa(us)) and case-sensitive globs.
		type rule struct {
			Kind uint32
			Glob string
		}
		type filter struct {
			Name  string
			Rules []rule
		}
		f := filter{Name: p.filter}
		for _, ext := range p.extensions {
			glob := "*."
			for _, letter := range ext[1:] {
				glob += "[" + string(letter) + strings.ToUpper(string(letter)) + "]"
			}
			f.Rules = append(f.Rules, rule{Glob: glob})
		}
		opts["filters"] = dbus.MakeVariant([]filter{f})
	}
	return opts
}

const (
	portalService = "org.freedesktop.portal.Desktop"
	portalRoot    = "/org/freedesktop/portal/desktop"
	portalRequest = "org.freedesktop.portal.Request"
)

func (p pathPicker) portalPath(parent string) (string, error) {
	// Subscribe on a private connection before OpenFile so even an
	// immediate response is queued. Closing it drops both subscriptions.
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", errNoPicker
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	if conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(portalService),
		dbus.WithMatchInterface(portalRequest), dbus.WithMatchMember("Response")) != nil ||
		conn.AddMatchSignalContext(ctx, dbus.WithMatchSender("org.freedesktop.DBus"),
			dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, portalService)) != nil {
		return "", errNoPicker
	}

	portal := conn.Object(portalService, portalRoot)
	var handle dbus.ObjectPath
	err = portal.CallWithContext(ctx, "org.freedesktop.portal.FileChooser.OpenFile", 0,
		parent, p.title, p.portalOptions()).Store(&handle)
	if err != nil {
		return "", errNoPicker
	}
	// The start-up timeout must not limit the user's browsing time.
	for sig := range signals {
		if sig.Name == "org.freedesktop.DBus.NameOwnerChanged" && len(sig.Body) == 3 && sig.Body[1] != "" {
			break
		}
		if sig.Path == handle && sig.Name == portalRequest+".Response" {
			return portalResult(sig.Body)
		}
	}
	return "", errors.New("file chooser disconnected")
}

func portalResult(body []any) (string, error) {
	var status uint32
	var results map[string]dbus.Variant
	if err := dbus.Store(body, &status, &results); err != nil || status > 2 {
		return "", errors.New("file chooser failed")
	}
	// GTK reports Escape as 2 ("other") and Cancel as 1. In both cases
	// the chooser already opened, so do not follow it with a second one.
	if status != 0 {
		return "", nil
	}
	uris, _ := results["uris"].Value().([]string)
	if len(uris) != 1 {
		return "", errNonlocal
	}
	// Parse once as a URL. '+' is literal and %23 belongs in the path.
	u, err := url.Parse(uris[0])
	if err != nil || u.Scheme != "file" || u.Host != "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || !filepath.IsAbs(u.Path) {
		return "", errNonlocal
	}
	return u.Path, nil
}
