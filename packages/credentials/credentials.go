//go:build !android && !ios

// Package credentials keeps a per-notebook device key in the signed-in
// desktop user's OS credential store. It never handles a notebook password.
package credentials

import (
	"errors"
	"fmt"
	"regexp"
)

const keySize = 32

// ErrUnavailable indicates that the desktop credential service is missing,
// still starting or locked. A missing entry alone returns nil, nil.
var ErrUnavailable = errUnavailable

// ErrDenied means a user or the desktop declined access. Do not immediately
// ask again or enroll the key with another provider.
var ErrDenied = errors.New("access to the desktop wallet was declined")

var (
	fingerprint    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errInvalid     = errors.New("invalid device credential")
	errUnavailable = errors.New("system credential store unavailable or locked")
)

// Load returns nil, nil if the system store has no entry for this notebook.
// The caller owns the returned buffer and should clear it after use.
func Load(id string) ([]byte, error) {
	if !fingerprint.MatchString(id) {
		return nil, errInvalid
	}
	return load(id)
}

// Store creates or replaces a device key. There is no plaintext fallback.
func Store(id string, key []byte) error {
	if !fingerprint.MatchString(id) || len(key) != keySize {
		return errInvalid
	}
	return store(id, key)
}

// Delete succeeds if the key has already been forgotten.
func Delete(id string) error {
	if !fingerprint.MatchString(id) {
		return errInvalid
	}
	return remove(id)
}

// ErrNoService distinguishes an absent keyring from locked credentials.
// Only an absent service permits enrolling through a secondary provider.
var ErrNoService = fmt.Errorf("%w: no keyring", ErrUnavailable)

// MaxCredentialSize bounds a sealed 32-byte OS credential, including a
// possible TPM policy and the text envelope.
const MaxCredentialSize = 64 << 10
