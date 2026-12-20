package notebook

import (
	"testing"

	"dense.notes/packages/secret"
)

func testSecret(t *testing.T, password string) *secret.SecretString {
	s := secret.FromString(password)
	t.Cleanup(s.Destroy)
	return s
}

func openTest(dir, password string, setup bool) (*Book, error) {
	s := secret.FromString(password)
	defer s.Destroy()
	return Open(dir, s, setup)
}

func openTestApp(dir, password string, setup bool, upload Upload) (*Book, error) {
	s := secret.FromString(password)
	defer s.Destroy()
	return OpenApp(dir, s, setup, upload)
}
