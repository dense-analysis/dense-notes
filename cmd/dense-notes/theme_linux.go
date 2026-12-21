//go:build linux && !android

package main

import (
	"context"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"github.com/godbus/dbus/v5"
)

const (
	appearance = "org.freedesktop.appearance"
	kdeColors  = "org.kde.kdeglobals.Colors:"
)

// Read both the standard appearance settings and Plasma's color roles in
// one bounded call. A missing or slow portal must not hold up startup.
func desktopPalette(_ fyne.ThemeVariant) palette {
	var settings map[string]map[string]dbus.Variant
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		if bus, err := dbus.SessionBus(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
			defer cancel()
			obj := bus.Object(portalService, portalRoot)
			_ = obj.CallWithContext(ctx, "org.freedesktop.portal.Settings.ReadAll", 0,
				[]string{appearance, kdeColors + "*"}).Store(&settings)
		}
	}
	return portalPalette(settings, os.Getenv("FYNE_THEME"))
}

func portalPalette(settings map[string]map[string]dbus.Variant, override string) palette {
	system := settings[appearance]
	variant := theme.VariantLight
	if system["color-scheme"].Value() == uint32(1) {
		variant = theme.VariantDark
	}
	switch override {
	case "light":
		variant = theme.VariantLight
	case "dark":
		variant = theme.VariantDark
	}
	p := defaultPalette(variant)
	p.reduceMotion = system["reduced-motion"].Value() == uint32(1)
	if override == "dark" || override == "light" {
		return p
	}
	var accent struct{ R, G, B float64 }
	if value, ok := system["accent-color"]; ok && value.Store(&accent) == nil {
		valid := func(c float64) bool { return c >= 0 && c <= 1 }
		if valid(accent.R) && valid(accent.G) && valid(accent.B) {
			p.accent = color.NRGBA{uint8(accent.R*255 + .5), uint8(accent.G*255 + .5), uint8(accent.B*255 + .5), 255}
		}
	}
	// Plasma publishes RGB strings. Accept complete pairs so a partial
	// settings response cannot mix light text and a light background.
	kde := func(group, role string) (color.NRGBA, bool) {
		value, _ := settings[kdeColors+group][role].Value().(string)
		channels := strings.Split(value, ",")
		var rgb [3]uint8
		if len(channels) != 3 {
			return color.NRGBA{}, false
		}
		for i, c := range channels {
			v, err := strconv.ParseUint(strings.TrimSpace(c), 10, 8)
			if err != nil {
				return color.NRGBA{}, false
			}
			rgb[i] = uint8(v)
		}
		return color.NRGBA{rgb[0], rgb[1], rgb[2], 255}, true
	}
	bg, hasBackground := kde("View", "BackgroundNormal")
	fg, hasText := kde("View", "ForegroundNormal")
	if hasBackground && hasText && contrast(fg, bg) >= 4.5 {
		if luminance(bg) < luminance(fg) {
			p.variant = theme.VariantDark
		} else {
			p.variant = theme.VariantLight
		}
		p.paper, p.ink = bg, fg
		p.sidebar = blend(bg, fg, 7)
		p.button = blend(bg, fg, 10)
	}
	if c, ok := kde("Window", "BackgroundNormal"); ok && contrast(c, p.ink) >= 4.5 {
		p.sidebar = c
	}
	if c, ok := kde("Button", "BackgroundNormal"); ok && contrast(c, p.ink) >= 4.5 {
		p.button = c
	}
	if c, ok := kde("Selection", "BackgroundNormal"); ok {
		p.accent = c
	}
	p.finish()
	return p
}
