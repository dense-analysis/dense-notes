package main

import (
	"bufio"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/credentials"
	"dense.notes/packages/notebook"
	"dense.notes/packages/secret"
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
		(&unlockWindow{w: w}).passwordForm(false, tc.err, func(p *secret.SecretString) { p.Destroy() })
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
	var received []*secret.SecretString
	submit := func(value *secret.SecretString) { t.Cleanup(value.Destroy); received = append(received, value) }
	focused := func() *widget.Entry {
		t.Helper()
		var e *widget.Entry
		switch f := w.Canvas().Focused().(type) {
		case *passwordEntry:
			e = &f.Entry
		case *widget.Entry:
			e = f
		}
		if e == nil || !e.Password || e.MultiLine {
			t.Fatal("expected focus on a masked password field")
		}
		return e
	}
	enter := func() { focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn}) }
	(&unlockWindow{w: w}).passwordForm(true, nil, submit)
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
	if len(received) != 1 || !matchesInput(received[0], password) || first.Text != "" || second.Text != "" {
		t.Fatal("setup changed the password or retained field contents")
	}

	(&unlockWindow{w: w}).passwordForm(false, errors.New("Try again"), submit)
	unlock := focused()
	unlock.TypedShortcut(&fyne.ShortcutPaste{Clipboard: a.Clipboard()})
	enter()
	if len(received) != 2 || !matchesInput(received[1], password) || unlock.Text != "" {
		t.Fatal("unlock did not accept the pasted password via Enter")
	}
}

func TestSetupPasswordPaste(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Dense Notes")
	defer w.Close()
	const password = "  📝 offline notebook  "
	var submitted bool
	(&unlockWindow{w: w}).passwordForm(true, nil, func(p *secret.SecretString) {
		defer p.Destroy()
		if !matchesInput(p, password) {
			t.Fatal("changed the pasted password")
		}
		submitted = true
	})
	first := w.Canvas().Focused().(*passwordEntry)
	second := first.confirm
	test.Type(first, password)
	if second.Text != "" {
		t.Fatal("typing filled confirmation")
	}
	first.SetText("")
	a.Clipboard().SetContent(password)
	paste := &fyne.ShortcutPaste{Clipboard: a.Clipboard()}
	second.SetText("manual")
	first.TypedShortcut(paste)
	if second.Text != "manual" {
		t.Fatal("paste overwrote a manual confirmation")
	}
	first.SetText("")
	second.SetText("")
	first.TypedShortcut(paste)
	if first.Text != password || second.Text != password || submitted || w.Canvas().Focused() != first {
		t.Fatal("paste should fill both fields and wait for the user")
	}
	for _, obj := range test.LaidOutObjects(w.Content()) {
		if b, ok := obj.(*widget.Button); ok && b.Text == "Create notebook" {
			test.Tap(b)
		}
	}
	first.Undo()
	second.Undo()
	if !submitted || first.Text != "" || second.Text != "" {
		t.Fatal("setup did not submit and clear both fields")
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
	value, err := pipedPassword(r)
	defer value.Destroy()
	if err != nil || !matchesInput(value, "  off line  ") {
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

func matchesInput(value *secret.SecretString, want string) bool {
	var match bool
	err := value.WithString(func(text string) error { match = text == want; return nil })
	return err == nil && match
}

func fixturePassword(t testing.TB) *secret.SecretString {
	p := secret.FromString("dense-fixture-42")
	t.Cleanup(p.Destroy)
	return p
}

func TestPipedPasswordRejectsTruncatedLines(t *testing.T) {
	for _, data := range []string{"", "\n", "\r\n", strings.Repeat("x", bufio.MaxScanTokenSize+1)} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer w.Close()
			_, _ = w.WriteString(data)
		}()
		value, err := pipedPassword(r)
		r.Close()
		<-done
		if err == nil || value != nil {
			value.Destroy()
			t.Fatal("accepted empty or oversized input")
		}
	}
}
