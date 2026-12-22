package main

import (
	"errors"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"golang.org/x/sys/windows"
)

var displayAffinity = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowDisplayAffinity")

func windowCapture(w fyne.Window) captureControl {
	return captureControl{set: func(block bool) error {
		var hwnd uintptr
		if native, ok := w.(driver.NativeWindow); ok {
			native.RunNative(func(ctx any) {
				win, _ := ctx.(driver.WindowsWindowContext)
				hwnd = win.HWND
			})
		}
		if hwnd == 0 || displayAffinity.Find() != nil {
			return errors.New("the Windows screen capture setting is unavailable")
		}
		// Exclude the top-level window from supported Windows capture APIs.
		// Earlier versions of Windows show a blank window instead.
		const excludeFromCapture = 0x11
		var affinity uintptr // WDA_NONE
		if block {
			affinity = excludeFromCapture
		}
		if ok, _, err := displayAffinity.Call(hwnd, affinity); ok == 0 {
			return fmt.Errorf("Windows could not change screen capture protection: %w", err)
		}
		return nil
	}}
}
