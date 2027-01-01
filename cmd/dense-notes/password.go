package main

import (
	"bufio"
	"errors"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"dense.notes/packages/credentials"
	"dense.notes/packages/icons"
	"dense.notes/packages/notebook"
	"dense.notes/packages/secret"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// Read one line only on explicit request. Refuse terminals, which could echo
// the password, and never use piped input to create a notebook.
func pipedPassword(input *os.File) (*secret.SecretString, error) {
	info, err := input.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return nil, errors.New("Use a pipe to supply the password.")
	}
	// Supply a single bounded buffer so Scanner cannot leave earlier
	// copies behind on growth. Wipe the entire read, including any second line.
	var password *secret.SecretString
	scratch, err := secret.Build(bufio.MaxScanTokenSize, func(buf []byte) error {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(buf, len(buf))
		if !scanner.Scan() || len(scanner.Bytes()) == 0 {
			return errors.New("Could not read a password from the pipe.")
		}
		password = secret.New(scanner.Bytes())
		return nil
	})
	scratch.Destroy()
	return password, err
}

type unlockWindow struct {
	w       fyne.Window
	capture captureControl
}

func (u *unlockWindow) requestPassword(method unlockMethod, previous error) {
	w := u.w
	setup, err := notebook.DesktopNeedsSetup()
	if err != nil {
		w.SetContent(widget.NewLabel("Could not open your notes."))
		dialog.ShowError(err, w)
		return
	}

	if method == savedUnlock {
		if !setup {
			sizeUnlockWindow(w, fyne.NewSize(510, 310))
			u.openNotebook(savedUnlock, false, notebook.TryOpenRememberedDesktop,
				func(err error) {
					u.requestPassword(recoveryMethod(err), err)
				})
			return
		}
		method = manualUnlock
	}

	open := func(password *secret.SecretString) {
		u.openNotebook(method, setup, func() (*notebook.Book, error) {
			defer password.Destroy()
			return notebook.OpenDesktop(password, setup)
		}, func(err error) {
			u.requestPassword(method, err)
		})
	}
	if method == pipeUnlock && !setup && previous == nil {
		password, err := pipedPassword(os.Stdin)
		if err == nil {
			sizeUnlockWindow(w, fyne.NewSize(510, 310))
			open(password)
			return
		}
		previous = err
	}
	u.passwordForm(setup, previous, open)
}

type unlockMethod int

const (
	savedUnlock unlockMethod = iota
	manualUnlock
	pipeUnlock
	sessionUnlock
)

// A cancelled wallet dialog must not pop up again when the user enters
// the notebook password, even if the first password attempt was wrong.
func recoveryMethod(err error) unlockMethod {
	if errors.Is(err, credentials.ErrDenied) {
		return sessionUnlock
	}
	return manualUnlock
}

// At desktop login the credential service can start just after the app.
// Retry a quick service failure once on the opening worker. A missing or
// corrupt key, wrong password or slow service timeout goes straight through.
func retryCredential(err error, started time.Time) bool {
	if !errors.Is(err, credentials.ErrUnavailable) || time.Since(started) >= time.Second {
		return false
	}
	time.Sleep(500 * time.Millisecond)
	return true
}

func (method unlockMethod) try(open func() (*notebook.Book, error), remember func(*notebook.Book) error) (*notebook.Book, string, error) {
	started := time.Now()
	b, err := open()
	if method == savedUnlock && b == nil && retryCredential(err, started) {
		b, err = open()
	}
	if err != nil || b == nil || method != manualUnlock {
		return b, "", err
	}

	started = time.Now()
	err = remember(b)
	if retryCredential(err, started) {
		err = remember(b)
	}
	if errors.Is(err, credentials.ErrDenied) {
		return b, "Automatic unlock needs permission to save a key. Allow Dense Notes access to your desktop wallet.", nil
	}
	var fileErr *os.PathError
	if errors.As(err, &fileErr) {
		return b, "Automatic unlock could not save its local record. Check disk space and notebook folder permissions.", nil
	}
	if err != nil {
		return b, "Secure storage unavailable. Unlock your desktop wallet before the next launch. You may need your notebook password again.", nil
	}
	return b, "", nil
}

func (u *unlockWindow) openNotebook(method unlockMethod, setup bool,
	open func() (*notebook.Book, error), retry func(error)) {
	w := u.w
	progress := "Unlocking notes…"
	if setup {
		progress = "Creating notebook…"
	} else if method == savedUnlock {
		progress = "Opening notes…"
	}
	// Finish any encryption or system keychain write before closing.
	closing := false
	w.SetCloseIntercept(func() { closing = true })
	w.SetContent(container.NewCenter(widget.NewLabel(progress)))
	go func() {
		b, status, err := method.try(open, (*notebook.Book).RememberDevice)
		fyne.Do(func() {
			w.SetCloseIntercept(nil)
			switch {
			case closing:
				if b != nil {
					b.Close()
				}
				w.Close()
			case err != nil || b == nil:
				retry(err)
			default:
				u.showNotebook(b, status, setup)
			}
		})
	}()
}

// Fyne sends keyboard and context-menu paste through the same shortcut.
// Keep typed passwords and edits to either field independent.
type passwordEntry struct {
	widget.Entry
	confirm *widget.Entry
}

func (e *passwordEntry) TypedShortcut(shortcut fyne.Shortcut) {
	_, paste := shortcut.(*fyne.ShortcutPaste)
	fill := paste && e.confirm != nil && e.Text == "" && e.confirm.Text == ""
	e.Entry.TypedShortcut(shortcut)
	if fill {
		e.confirm.SetText(e.Text)
	}
}

func startupHeader(title string) *fyne.Container {
	logo := canvas.NewImageFromResource(icons.Resource("logo"))
	logo.SetMinSize(fyne.NewSquareSize(34))
	logo.FillMode = canvas.ImageFillContain
	return container.NewHBox(logo, inset(0, 0, 8, 0, heading(title, 22, colors.ink)))
}

func (u *unlockWindow) passwordForm(setup bool, previous error, submit func(*secret.SecretString)) {
	w := u.w
	title, action := "Unlock Dense Notes", "Unlock"
	description := "Enter your notebook password or paste it from your password manager."
	height := float32(345)
	if setup {
		title, action = "Protect your notes", "Create notebook"
		description = "Choose at least 12 characters. Use the same password on every device you sync."
		height = 455
	}
	password := &passwordEntry{}
	password.Password = true
	password.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	password.ExtendBaseWidget(password)
	confirm := widget.NewPasswordEntry()
	form := container.NewVBox(startupHeader(title), inset(6, 8, 0, 0, hint(description)), heading("Notebook password", 13, colors.ink), password)
	if setup {
		password.confirm = confirm
		form.Add(inset(8, 0, 0, 0, heading("Confirm password", 13, colors.ink)))
		form.Add(confirm)
		form.Add(inset(8, 0, 0, 0, hint("Save this password in a password manager. Dense Notes cannot recover it.")))
	}

	retry := !setup && (errors.Is(previous, credentials.ErrDenied) || errors.Is(previous, credentials.ErrUnavailable))
	if !retry {
		form.Add(inset(6, 0, 0, 0, hint("Allow access to your system keychain to open this notebook automatically.")))
	}
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	status.Importance = widget.DangerImportance
	if retry {
		status.SetText("Couldn’t access your desktop wallet. Try again or enter your notebook password.")
	} else if previous != nil {
		status.SetText(previous.Error())
	}
	form.Add(status)
	reset := func() {
		password.SetText("")
		confirm.SetText("")
	}
	w.SetCloseIntercept(func() {
		reset()
		w.SetCloseIntercept(nil)
		w.Close()
	})
	send := widget.NewButton(action, func() {
		switch {
		case strings.TrimSpace(password.Text) == "" || setup && utf8.RuneCountInString(password.Text) < 12:
			if setup {
				status.SetText("Choose a password of at least 12 characters.")
			} else {
				status.SetText("Enter your notebook password.")
			}
			w.Canvas().Focus(password)
		case setup && password.Text != confirm.Text:
			status.SetText("Passwords do not match. Confirm your password again.")
			confirm.SetText("")
			w.Canvas().Focus(confirm)
		default:
			value := secret.FromString(password.Text)
			reset()
			submit(value)
		}
	})
	send.Importance = widget.HighImportance
	if retry {
		form.Add(buttonRow(widget.NewButton("Retry automatic unlock", func() {
			reset()
			u.requestPassword(savedUnlock, nil)
		}), send))
	} else {
		form.Add(send)
	}
	password.OnSubmitted = func(string) {
		if setup {
			w.Canvas().Focus(confirm)
		} else {
			send.OnTapped()
		}
	}
	confirm.OnSubmitted = func(string) { send.OnTapped() }
	w.SetContent(container.NewCenter(minimum(396, 0, form)))
	sizeUnlockWindow(w, fyne.NewSize(510, height))
	w.Canvas().Focus(password)
}
