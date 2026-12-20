// Package clipboard reads the HTML flavor of a native paste, when available.
package clipboard

import (
	"context"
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
