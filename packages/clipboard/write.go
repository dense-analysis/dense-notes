package clipboard

import (
	"errors"
	"strings"
)

// WriteHTML offers HTML and a plain text alternative on the system clipboard.
// The editor can fall back to its ordinary text clipboard on failure.
func WriteHTML(plain, rich string) error {
	return WriteImage(plain, rich, nil)
}

// WriteImage includes native image data when a diagram was selected alone.
func WriteImage(plain, rich string, image []byte) error {
	if rich == "" {
		return errors.New("no formatted clipboard content")
	}
	// The system clipboard formats use NUL-terminated strings.
	return writeHTML(strings.ReplaceAll(plain, "\x00", "�"), strings.ReplaceAll(rich, "\x00", "�"), image)
}
