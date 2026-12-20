//go:build !android && !ios

// Package credentials keeps a per-notebook device key in the signed-in
// desktop user's OS credential store. It never handles a notebook password.
package credentials

import (
	"errors"
	"regexp"
)

const keySize = 32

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
