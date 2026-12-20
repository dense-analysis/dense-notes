//go:build !cgo || ci || android || ios || wasm

package main

import "fyne.io/fyne/v2"

func startupWorkArea(fyne.Window, bool) (fyne.Size, bool) {
	return fyne.Size{}, false
}
