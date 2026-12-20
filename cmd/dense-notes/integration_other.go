//go:build !linux

package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"net/url"
)

func (ui *notesWindow) driveHelp() (string, *widget.Button) {
	return "Sign in to Google Drive for desktop. Select Refresh and choose My Drive below.", widget.NewButton("Get Drive for desktop", func() {
		setup, _ := url.Parse("https://www.google.com/drive/download/")
		if err := fyne.CurrentApp().OpenURL(setup); err != nil {
			dialog.ShowError(err, ui.w)
		}
	})
}

func registerDesktopIcon() {}
