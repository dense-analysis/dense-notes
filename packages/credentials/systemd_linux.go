//go:build linux && !android

package credentials

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"
)

const systemdCreds = "/usr/bin/systemd-creds"

// UserCredential seals or opens a device key with the OS user's credential
// service. Do not use PATH, a terminal, inherited loader settings or
// plaintext temporary files. --user requires systemd 256 or later.
func UserCredential(id string, input []byte, seal bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return runCredential(ctx, systemdCreds, id, input, seal)
}

type credentialOutput struct {
	data  []byte
	limit int
}

func (credentialOutput) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "[REDACTED]") }

func (w *credentialOutput) Write(p []byte) (int, error) {
	if len(p) > w.limit-len(w.data) {
		return 0, errInvalid
	}
	w.data = append(w.data, p...)
	return len(p), nil
}

func runCredential(ctx context.Context, helper, id string, input []byte, seal bool) ([]byte, error) {
	if !fingerprint.MatchString(id) || seal && len(input) != keySize || !seal && (len(input) == 0 || len(input) > MaxCredentialSize) {
		return nil, errInvalid
	}
	verb, limit := "decrypt", keySize
	if seal {
		verb, limit = "encrypt", MaxCredentialSize
	}
	cmd := exec.CommandContext(ctx, helper, "--user", "--with-key=host", "--name=app.densenotes."+id,
		"--newline=no", "--no-pager", verb, "-", "-")
	cmd.Env = []string{"LANG=C"}
	cmd.Stdin = bytes.NewReader(input)
	cmd.WaitDelay = 200 * time.Millisecond
	// systemd-creds does not support --no-ask-password. A new session
	// has no controlling terminal, and only the pipes above carry data.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Preallocate so short reads never reallocate partial plaintext.
	out := credentialOutput{data: make([]byte, 0, limit), limit: limit}
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		clear(out.data)
		return nil, errUnavailable
	}
	if seal && len(out.data) <= keySize || !seal && len(out.data) != keySize {
		clear(out.data)
		return nil, errInvalid
	}
	return out.data, nil
}
