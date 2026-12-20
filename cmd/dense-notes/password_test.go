package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/credentials"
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
		{"wallet refused save", manualUnlock, book, nil, credentials.ErrDenied, true, "needs permission"},
		{"record write failed", manualUnlock, book, nil, &os.PathError{Op: "write", Path: "private", Err: os.ErrPermission}, true, "folder permissions"},
		{"wallet cancelled", recoveryMethod(credentials.ErrDenied), book, nil, nil, false, ""},
		{"recover missing key", recoveryMethod(nil), book, nil, nil, true, ""},
		{"stdin", pipeUnlock, book, nil, nil, false, ""},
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
				(status == "") != (tc.status == "") || !strings.Contains(status, tc.status) || strings.Contains(status, "private") {
				t.Fatalf("book %p, error %v, saved %t, status %q", got, err, saved, status)
			}
		})
	}
}

func TestUnlockWarningIsVisibleAndNonblocking(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	before := ui.w.Content()
	const warning = "Automatic unlock could not save the key."
	ui.showUnlockWarning(warning)
	ui.w.Resize(fyne.NewSize(680, 520))
	var message *widget.Label
	var dismiss *widget.Button
	for _, obj := range test.LaidOutObjects(ui.w.Content()) {
		switch v := obj.(type) {
		case *widget.Label:
			if v.Text == warning {
				message = v
			}
		case *widget.Button:
			if v.Text == "Dismiss" {
				dismiss = v
			}
		}
	}
	if message == nil || dismiss == nil || ui.w.Canvas().Overlays().Top() != nil {
		t.Fatal("expected a non-modal warning")
	}
	test.Tap(dismiss)
	if ui.unlockWarning != warning || before.Position().Y != 0 {
		t.Fatal("dismissal must restore the editor area and retain the Settings explanation")
	}
}

func TestWalletRefusalGivesOneRecoveryPrompt(t *testing.T) {
	reads := 0
	b, _, err := savedUnlock.try(func() (*notebook.Book, error) {
		reads++
		return nil, credentials.ErrDenied
	}, func(*notebook.Book) error {
		t.Fatal("attempted to save a credential after refusal")
		return nil
	})
	if reads != 1 || b != nil || !errors.Is(err, credentials.ErrDenied) {
		t.Fatalf("wallet opened %d times, error %v", reads, err)
	}
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Dense Notes")
	defer w.Close()
	for _, tc := range []struct {
		err   error
		retry bool
	}{{credentials.ErrDenied, true}, {credentials.ErrUnavailable, true}, {nil, false}, {errors.New("incorrect password"), false}} {
		passwordForm(w, false, tc.err, func(string) {})
		retry := false
		for _, item := range test.LaidOutObjects(w.Content()) {
			if button, ok := item.(*widget.Button); ok && button.Text == "Retry automatic unlock" {
				retry = true
			}
		}
		if retry != tc.retry {
			t.Errorf("wallet retry visible = %v for %v", retry, tc.err)
		}
	}
}

func TestDesktopUnlockRetriesOnlyUnavailableStorage(t *testing.T) {
	book := &notebook.Book{}
	for _, tc := range []struct {
		name         string
		method       unlockMethod
		failTwice    bool
		opens, saves int
	}{
		{"starting service", savedUnlock, false, 2, 0},
		{"locked service", savedUnlock, true, 2, 0},
		{"delayed save", manualUnlock, false, 1, 2},
		{"locked save", manualUnlock, true, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opens, saves := 0, 0
			got, warning, err := tc.method.try(func() (*notebook.Book, error) {
				opens++
				if tc.method == savedUnlock && (opens == 1 || tc.failTwice) {
					return nil, credentials.ErrUnavailable
				}
				return book, nil
			}, func(b *notebook.Book) error {
				saves++
				if b != book {
					t.Fatal("retried a different notebook")
				}
				if saves == 1 || tc.failTwice {
					return credentials.ErrUnavailable
				}
				return nil
			})
			if opens != tc.opens || saves != tc.saves {
				t.Fatalf("opened %d times, saved %d", opens, saves)
			}
			if tc.method == savedUnlock && tc.failTwice {
				if got != nil || !errors.Is(err, credentials.ErrUnavailable) {
					t.Fatal("expected password recovery")
				}
				return
			}
			if got != book || err != nil || (warning != "") != tc.failTwice {
				t.Fatalf("unlock %p, warning %q, error %v", got, warning, err)
			}
		})
	}
	if retryCredential(credentials.ErrUnavailable, time.Now().Add(-5*time.Second)) {
		t.Fatal("credential timeout must not double the startup wait")
	}
}

func TestAutomaticUnlockSettings(t *testing.T) {
	ui, _ := testWindow(t)
	ui.create()
	ui.w.Resize(fyne.NewSize(808, 510))
	for _, warning := range []string{"", "Secure storage unavailable."} {
		ui.unlockWarning = warning
		ui.settings()
		settings := ui.w.Canvas().Overlays().Top()
		found := false
		for _, obj := range test.LaidOutObjects(settings) {
			switch v := obj.(type) {
			case *widget.Button:
				if strings.Contains(v.Text, "Forget") {
					t.Fatal("unexpected manual unlock control")
				}
			case *widget.Label:
				if strings.Contains(v.Text, "unlocks your notebook") || v.Text == "Automatic unlock" {
					t.Fatalf("redundant status %q", v.Text)
				}
				if warning != "" && v.Text == warning {
					found = true
				}
			}
		}
		if found != (warning != "") {
			t.Fatalf("missing storage warning %q", warning)
		}
		settings.Hide()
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
