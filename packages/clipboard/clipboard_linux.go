// Package clipboard reads and writes native HTML clipboard formats.
package clipboard

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

func HTML() string {
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if b, err := exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", "text/html").Output(); err == nil {
			return string(b)
		}
	}
	if os.Getenv("DISPLAY") != "" {
		b, _ := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-o", "-t", "text/html").Output()
		return string(b)
	}
	return ""
}

// A native selection owner can offer several formats at once. The command
// line tools used for HTML paste can publish only one MIME type at a time.
var offerClipboard func(plain, rich string, image []byte) error

func writeHTML(plain, rich string, image []byte) error {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return errors.New("no desktop clipboard available")
	}
	if offerClipboard != nil && offerClipboard(plain, rich, image) == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	mime, data := "text/html", []byte(rich)
	if len(image) > 0 {
		mime, data = "image/png", image
	}
	var cmd *exec.Cmd
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "":
		cmd = exec.CommandContext(ctx, "wl-copy", "--type", mime)
	case os.Getenv("DISPLAY") != "":
		cmd = exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-i", "-t", mime)
	default:
		return errors.New("no desktop clipboard available")
	}
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}
