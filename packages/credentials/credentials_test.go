//go:build !android && !ios

package credentials

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestValidateDeviceCredentials(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, invalid := range []string{"", strings.ToUpper(id), id[1:], id + "1", id + "\x00", strings.Repeat("z", 64)} {
		if key, err := Load(invalid); !errors.Is(err, errInvalid) || key != nil {
			t.Fatal("accepted an invalid credential identifier")
		}
		if !errors.Is(Store(invalid, make([]byte, keySize)), errInvalid) || !errors.Is(Delete(invalid), errInvalid) {
			t.Fatal("allowed mutation with an invalid identifier")
		}
	}
	for _, size := range []int{0, keySize - 1, keySize + 1} {
		if !errors.Is(Store(id, make([]byte, size)), errInvalid) {
			t.Fatal("accepted an invalid key size")
		}
	}
}

// Use a disposable login keyring. Never access the developer's credential
// store as a side effect of running the ordinary test suite.
func TestSystemCredentialStore(t *testing.T) {
	if os.Getenv("DENSE_TEST_CREDENTIALS") != "1" {
		t.Skip("requires a disposable system credential store")
	}
	var idBytes [32]byte
	rand.Read(idBytes[:])
	id := hex.EncodeToString(idBytes[:])
	check := func(want []byte) {
		t.Helper()
		got, err := Load(id)
		if err != nil || (got == nil) != (want == nil) || !bytes.Equal(got, want) {
			t.Fatalf("credential read did not match: %v", err)
		}
		clear(got)
	}
	check(nil)
	t.Cleanup(func() {
		if err := Delete(id); err != nil {
			t.Error(err)
		}
	})
	key := make([]byte, keySize)
	for range 2 {
		rand.Read(key)
		key[0], key[10] = 0, 255 // Exercise binary values, including a NUL.
		want := bytes.Clone(key)
		if err := Store(id, key); err != nil {
			t.Fatal(err)
		}
		clear(key)
		check(want)
	}
	if err := Delete(id); err != nil {
		t.Fatal(err)
	}
	check(nil)
}
