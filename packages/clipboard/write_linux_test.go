package clipboard

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestNativeClipboard(t *testing.T) {
	image := testNativeClipboard(t)
	wayland := os.Getenv("WAYLAND_DISPLAY") != ""
	text := "UTF8_STRING"
	if wayland {
		text = "text/plain"
	}
	for target, expected := range map[string][]byte{text: []byte(clipboardText), "image/png": image} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-o", "-t", target)
		if wayland {
			cmd = exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", target)
		}
		data, err := cmd.Output()
		cancel()
		if err != nil || !bytes.Equal(data, expected) {
			t.Fatalf("wrong %s payload (%d bytes), %v", target, len(data), err)
		}
	}
}
