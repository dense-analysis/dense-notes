//go:build !windows

package main

import "fyne.io/fyne/v2"

// Only offer the checkbox where the OS supports window capture exclusion.
func windowCapture(fyne.Window) captureControl { return captureControl{} }
