package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestDesktopRememberPolicy(t *testing.T) {
	book := &notebook.Book{}
	fail := errors.New("failed")
	for _, tc := range []struct {
		name        string
		method      unlockMethod
		book        *notebook.Book
		openErr     error
		keychainErr error
		save        bool
		status      string
	}{
		{"automatic", savedUnlock, book, nil, nil, false, ""},
		{"no key", savedUnlock, nil, nil, nil, false, ""},
		{"locked keychain", savedUnlock, nil, fail, nil, false, ""},
		{"password", manualUnlock, book, nil, nil, true, ""},
		{"invalid password", manualUnlock, nil, fail, nil, false, ""},
		{"cannot remember", manualUnlock, book, nil, fail, true, "Secure storage unavailable"},
		{"stdin", pipeUnlock, book, nil, nil, false, "unchanged"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := false
			got, status, err := tc.method.try(func() (*notebook.Book, error) {
				return tc.book, tc.openErr
			}, func(b *notebook.Book) error {
				if b != book || saved {
					t.Fatal("invalid keychain write")
				}
				saved = true
				return tc.keychainErr
			})
			if got != tc.book || err != tc.openErr || saved != tc.save ||
				(status == "") != (tc.status == "") || !strings.Contains(status, tc.status) {
				t.Fatalf("book %p, error %v, saved %t, status %q", got, err, saved, status)
			}
		})
	}
}

func TestForgetSavedUnlock(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.body.SetText("Still here")
	ui.w.Resize(fyne.NewSize(808, 510))
	ui.settings()
	settings := ui.w.Canvas().Overlays().Top()
	test.Tap(ui.forgetButton)
	var cancel *widget.Button
	var warning, confirm bool
	for _, obj := range test.LaidOutObjects(ui.w.Canvas().Overlays().Top()) {
		switch v := obj.(type) {
		case *widget.Label:
			if strings.Contains(v.Text, "password next time") {
				warning = true
			}
		case *widget.Button:
			if v.Text == "Cancel" {
				cancel = v
			}
			if v.Text == "Forget" {
				confirm = true
			}
		}
	}
	if cancel == nil || !warning || !confirm {
		t.Fatal("missing next-launch warning")
	}
	test.Tap(cancel)
	if ui.w.Canvas().Overlays().Top() != settings || !ui.forgetButton.Visible() {
		t.Fatal("cancel changed the saved unlock")
	}
	ui.forgetResult(errors.New("locked"))
	if !ui.forgetButton.Visible() || ui.forgetButton.Disabled() || !strings.Contains(ui.unlockInfo.Text, "try again") {
		t.Fatal("cannot retry forgetting the saved key")
	}
	ui.forgetResult(nil)
	if ui.forgetButton.Visible() || !strings.Contains(ui.unlockInfo.Text, "password") ||
		ui.selected.Text != "Still here" || ui.w.Canvas().Overlays().Top() != settings {
		t.Fatal("forget should leave the note open and update Settings")
	}
}

func TestPasswordForm(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Dense Notes")
	defer w.Close()
	var received []string
	submit := func(value string) { received = append(received, value) }
	focused := func() *widget.Entry {
		t.Helper()
		e, ok := w.Canvas().Focused().(*widget.Entry)
		if !ok || !e.Password || e.MultiLine {
			t.Fatal("expected focus on a masked password field")
		}
		return e
	}
	enter := func() { focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn}) }
	passwordForm(w, true, nil, submit)
	first := focused()
	first.SetText("short")
	enter()
	second := focused()
	if second == first {
		t.Fatal("confirmation field did not receive focus")
	}
	second.SetText("short")
	enter()
	if focused() != first || len(received) != 0 {
		t.Fatal("accepted a short password")
	}

	const password = "  📝 offline notebook  "
	first.SetText(password)
	enter()
	second.SetText("different")
	enter()
	if focused() != second || second.Text != "" || len(received) != 0 {
		t.Fatal("confirmation mismatch did not prompt a retry")
	}
	a.Clipboard().SetContent(password)
	second.TypedShortcut(&fyne.ShortcutPaste{Clipboard: a.Clipboard()})
	enter()
	first.Undo()
	second.Undo()
	if len(received) != 1 || received[0] != password || first.Text != "" || second.Text != "" {
		t.Fatal("setup changed the password or retained field contents")
	}

	passwordForm(w, false, errors.New("Try again"), submit)
	unlock := focused()
	unlock.TypedShortcut(&fyne.ShortcutPaste{Clipboard: a.Clipboard()})
	enter()
	if len(received) != 2 || received[1] != password || unlock.Text != "" {
		t.Fatal("unlock did not accept the pasted password via Enter")
	}
}

func TestPipedPassword(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if _, err := w.WriteString("  off line  \r\nextra\n"); err != nil {
		t.Fatal(err)
	}
	if value, err := pipedPassword(r); err != nil || value != "  off line  " {
		t.Fatal("password pipe did not preserve spaces or strip CRLF", err)
	}
	file, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := pipedPassword(file); err == nil {
		t.Fatal("accepted a file in place of a pipe")
	}
}
