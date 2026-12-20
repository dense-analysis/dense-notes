package main

import (
	"errors"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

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
