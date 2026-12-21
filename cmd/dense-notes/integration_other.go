//go:build !linux

package main

import (
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

func registerDesktopIcon() {}

func desktopPalette(variant fyne.ThemeVariant) palette {
	if runtime.GOOS == "darwin" {
		// Keep the existing light Mac presentation and control metrics.
		p := defaultPalette(theme.VariantLight)
		p.button, p.subtle = rgb(0xf4f5f7), rgb(0xf4f5f7)
		p.neutral, p.border = rgb(0x666b74), rgb(0xb8bfc9)
		p.selection, p.divider = rgb(0xb5d8ff), rgb(0xdfe1e4)
		return p
	}
	return defaultPalette(variant)
}
