//go:build linux && !android

package main

import (
	"testing"

	"fyne.io/fyne/v2/theme"
	"github.com/godbus/dbus/v5"
)

func TestPortalPalette(t *testing.T) {
	settings := map[string]map[string]dbus.Variant{
		appearance: {
			"color-scheme":   dbus.MakeVariant(uint32(1)),
			"accent-color":   dbus.MakeVariant(struct{ R, G, B float64 }{0, .75, .5}),
			"reduced-motion": dbus.MakeVariant(uint32(1)),
		},
	}
	if p := portalPalette(settings, ""); p.variant != theme.VariantDark || p.accent != rgb(0x00bf80) || !p.reduceMotion {
		t.Fatal("missing desktop appearance preferences", p)
	}
	settings[kdeColors+"View"] = map[string]dbus.Variant{
		"BackgroundNormal": dbus.MakeVariant("30, 31, 32"),
		"ForegroundNormal": dbus.MakeVariant("228,229,230"),
	}
	settings[kdeColors+"Window"] = map[string]dbus.Variant{"BackgroundNormal": dbus.MakeVariant("42,43,44")}
	settings[kdeColors+"Button"] = map[string]dbus.Variant{"BackgroundNormal": dbus.MakeVariant("53,54,55")}
	settings[kdeColors+"Selection"] = map[string]dbus.Variant{"BackgroundNormal": dbus.MakeVariant("255,183,40")}
	p := portalPalette(settings, "")
	if p.paper != rgb(0x1e1f20) || p.ink != rgb(0xe4e5e6) || p.button != rgb(0x353637) ||
		p.sidebar != rgb(0x2a2b2c) || p.accent != rgb(0xffb728) || p.onAccent != rgb(0) {
		t.Fatalf("KDE color roles lost: %+v", p)
	}
	if p := portalPalette(settings, "light"); p.variant != theme.VariantLight || p.ink != colors.ink || !p.reduceMotion {
		t.Fatal("explicit light appearance should keep reduced motion", p)
	}
}

func TestPaletteFallbacks(t *testing.T) {
	if p := portalPalette(nil, ""); p != defaultPalette(theme.VariantLight) {
		t.Fatal("unexpected theme without a portal")
	}
	settings := map[string]map[string]dbus.Variant{
		appearance:           {"accent-color": dbus.MakeVariant(struct{ R, G, B float64 }{1, -1, 0})},
		kdeColors + "View":   {"ForegroundNormal": dbus.MakeVariant("255,255,255")},
		kdeColors + "Button": {"BackgroundNormal": dbus.MakeVariant("256,1,2")},
	}
	if p := portalPalette(settings, ""); p != defaultPalette(theme.VariantLight) {
		t.Fatal("malformed colors changed theme", p)
	}
	settings[kdeColors+"Selection"] = map[string]dbus.Variant{"BackgroundNormal": dbus.MakeVariant("250,250,0")}
	p := portalPalette(settings, "")
	if contrast(p.paper, p.link) < 4.5 || contrast(p.accent, p.onAccent) < 4.5 {
		t.Fatal("bright desktop accent left text illegible", p)
	}
}
