package notebook

import (
	"strings"
	"testing"
)

func TestNewID(t *testing.T) {
	ids := make(map[string]bool)
	for range 256 {
		id := NewID()
		if !validID(id) || id[14] != '4' || !strings.ContainsRune("89ab", rune(id[19])) || ids[id] {
			t.Fatal("expected a unique canonical UUIDv4")
		}
		ids[id] = true
	}
	// Validation accepts canonical IDs independently of the generator.
	const old = "12345678-abcd-7def-8123-123456789abc"
	if !validID(old) {
		t.Fatal("cannot reopen an existing ID")
	}
	for _, invalid := range []string{"", strings.ToUpper(old), old[1:], old + "x", strings.ReplaceAll(old, "-", "x"), old[:35] + "/", "-" + old[1:]} {
		if validID(invalid) {
			t.Fatal("accepted an invalid ID", invalid)
		}
	}
}
