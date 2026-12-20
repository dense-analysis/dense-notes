// Package secret owns sensitive bytes. Owners must call Destroy. A copy
// of a SecretString shares ownership and revocation with the original.
package secret

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
)

const redacted = "[REDACTED]"

var errDestroyed = errors.New("secret unavailable")

// SecretString exposes no plaintext through formatting or serialization.
// Even when nested in an unexported field, reflection sees only a pointer.
type SecretString struct{ state *state }

type state struct {
	mu      sync.Mutex
	mem     *memory
	cleanup runtime.Cleanup
}

func (SecretString) String() string               { return redacted }
func (SecretString) GoString() string             { return redacted }
func (SecretString) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, redacted) }
func (SecretString) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// Build lets a decoder or a random source fill the destination directly.
// The slice is valid only until fill returns. An error or panic wipes it.
func Build(size int, fill func([]byte) error) (*SecretString, error) {
	m := allocate(size)
	ok := false
	defer func() {
		if !ok {
			m.release()
		}
	}()
	var err error
	sensitive(func() { err = fill(m.data) })
	if err != nil {
		return nil, err
	}
	m.hide()
	st := &state{mem: m}
	st.cleanup = runtime.AddCleanup(st, (*memory).release, m)
	ok = true
	return &SecretString{state: st}, nil
}

func New(b []byte) *SecretString {
	s, _ := Build(len(b), func(dst []byte) error { copy(dst, b); return nil })
	return s
}

// Take copies b and wipes the caller's bytes.
func Take(b []byte) *SecretString {
	defer clear(b)
	return New(b)
}

// FromString is for APIs which can only supply immutable text. Go cannot
// erase the source string. Prefer Take or Build when possible.
func FromString(text string) *SecretString {
	s, _ := Build(len(text), func(dst []byte) error { copy(dst, text); return nil })
	return s
}

func (s *SecretString) Len() int {
	if s == nil || s.state == nil {
		return 0
	}
	st := s.state
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.mem == nil {
		return 0
	}
	return len(st.mem.data)
}

// WithBytes serializes access with Destroy. Do not retain or change b,
// or call methods on this same secret from inside use.
func (s *SecretString) WithBytes(use func(b []byte) error) error {
	if s == nil || s.state == nil {
		return errDestroyed
	}
	st := s.state
	st.mu.Lock()
	defer st.mu.Unlock()
	defer runtime.KeepAlive(st)
	if st.mem == nil || !st.mem.show() {
		return errDestroyed
	}
	defer st.mem.hide()
	var err error
	sensitive(func() { err = use(st.mem.data) })
	return err
}

// WithString makes an immutable copy only for APIs that require it.
func (s *SecretString) WithString(use func(string) error) error {
	return s.WithBytes(func(b []byte) error { return use(string(b)) })
}

func (s *SecretString) Clone() (*SecretString, error) {
	var clone *SecretString
	err := s.WithBytes(func(b []byte) error { clone = New(b); return nil })
	return clone, err
}

// Destroy waits for any outstanding borrow, wipes the storage, and
// invalidates every handle. It is safe on nil and on repeated calls.
func (s *SecretString) Destroy() {
	if s == nil || s.state == nil {
		return
	}
	st := s.state
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.mem != nil {
		st.cleanup.Stop()
		st.mem.release()
		st.mem = nil
	}
	runtime.KeepAlive(st)
}
