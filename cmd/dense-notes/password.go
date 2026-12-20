package main

import (
	"bufio"
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"dense.notes/packages/icons"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// Read one line only on explicit request. Refuse terminals, which could echo
// the password, and never use piped input to create or migrate a notebook.
func pipedPassword(input *os.File) (string, error) {
	info, err := input.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return "", errors.New("Use a pipe to supply the password.")
	}
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() || len(scanner.Bytes()) == 0 {
		return "", errors.New("Could not read a password from the pipe.")
	}
	return scanner.Text(), nil
}

func requestPassword(w fyne.Window, fromPipe bool, previous error) {
	setup, err := notebook.DesktopNeedsSetup()
	if err != nil {
		w.SetContent(widget.NewLabel("Could not open your notes."))
		dialog.ShowError(err, w)
		return
	}
	open := func(password string) {
		// Let an in-progress conversion finish before closing this window.
		closing := false
		w.SetCloseIntercept(func() { closing = true })
		progress := "Unlocking notes…"
		if setup {
			progress = "Encrypting notes…"
		}
		w.SetContent(container.NewCenter(widget.NewLabel(progress)))
		go func() {
			b, err := notebook.OpenDesktop(password, setup)
			fyne.Do(func() {
				w.SetCloseIntercept(nil)
				switch {
				case closing:
					if b != nil {
						b.Close()
					}
					w.Close()
				case err != nil:
					requestPassword(w, false, err)
				default:
					showNotebook(w, b)
				}
			})
		}()
	}
	if fromPipe && !setup {
		password, err := pipedPassword(os.Stdin)
		if err == nil {
			open(password)
			return
		}
		previous = err
	}
	passwordForm(w, setup, previous, open)
}

func passwordForm(w fyne.Window, setup bool, previous error, submit func(string)) {
	title, action := "Unlock Dense Notes", "Unlock"
	description := "Enter your notebook password or paste it from your password manager."
	height := float32(310)
	if setup {
		title, action = "Protect your notes", "Encrypt notes"
		description = "Choose at least 12 characters. Use the same password on every device you sync."
		height = 460
	}
	logo := canvas.NewImageFromResource(icons.Resource("logo"))
	logo.SetMinSize(fyne.NewSquareSize(34))
	logo.FillMode = canvas.ImageFillContain
	header := container.NewHBox(logo, inset(0, 0, 8, 0, heading(title, 22, ink)))
	password := widget.NewPasswordEntry()
	confirm := widget.NewPasswordEntry()
	form := container.NewVBox(header, inset(6, 8, 0, 0, hint(description)), heading("Notebook password", 13, ink), password)
	if setup {
		form.Add(inset(8, 0, 0, 0, heading("Confirm password", 13, ink)))
		form.Add(confirm)
		form.Add(inset(8, 0, 0, 0, hint("Save this password in a password manager. Dense Notes cannot recover it.")))
		form.Add(hint("Existing notes will be encrypted. Older backups and Git history can still contain readable copies."))
	}

	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	status.Importance = widget.DangerImportance
	if previous != nil {
		status.SetText(previous.Error())
	}
	form.Add(status)
	send := widget.NewButton(action, func() {
		value := password.Text
		switch {
		case strings.TrimSpace(value) == "" || setup && utf8.RuneCountInString(value) < 12:
			if setup {
				status.SetText("Choose a password of at least 12 characters.")
			} else {
				status.SetText("Enter your notebook password.")
			}
			w.Canvas().Focus(password)
		case setup && value != confirm.Text:
			status.SetText("Passwords do not match. Confirm your password again.")
			confirm.SetText("")
			w.Canvas().Focus(confirm)
		default:
			password.SetText("")
			confirm.SetText("")
			submit(value)
		}
	})
	send.Importance = widget.HighImportance
	form.Add(send)
	password.OnSubmitted = func(string) {
		if setup {
			w.Canvas().Focus(confirm)
		} else {
			send.OnTapped()
		}
	}
	confirm.OnSubmitted = func(string) { send.OnTapped() }
	w.SetContent(container.NewCenter(minimum(396, 0, form)))
	w.Resize(fyne.NewSize(510, height))
	w.Canvas().Focus(password)
}
