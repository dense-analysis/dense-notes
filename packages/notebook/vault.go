package notebook

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"dense.notes/packages/secret"
	"golang.org/x/crypto/argon2"
)

// Version 1 fixes the KDF parameters, so untrusted input cannot request
// arbitrary memory or CPU costs. NULs tell Git to treat these files as binary.
const (
	vaultFile     = "vault"
	vaultMagic    = "Dense Notes\x00v1"
	noteMagic     = "Dense Note\x00v1"
	saltSize      = 16
	reservedIndex = len(vaultMagic) + saltSize
	gcmOverhead   = 12 + 16 // Random nonce and authentication tag.
)

type vault struct {
	header []byte
	aead   cipher.AEAD
}

func (b *Book) sessionVault() (*vault, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errClosed
	}
	return b.vault, nil
}

func derive(password *secret.SecretString, salt []byte, setup bool) (cipher.AEAD, error) {
	var aead cipher.AEAD
	err := password.WithBytes(func(raw []byte) error {
		if setup && (!utf8.Valid(raw) || utf8.RuneCount(raw) < 12 || len(bytes.TrimSpace(raw)) == 0) {
			return errors.New("choose a password of at least 12 characters")
		}
		// RFC 9106, section 4, second recommended Argon2id profile.
		key := argon2.IDKey(raw, salt, 3, 64*1024, 4, 32)
		defer clear(key)
		block, err := aes.NewCipher(key)
		if err != nil {
			return err
		}
		aead, err = cipher.NewGCMWithRandomNonce(block)
		return err
	})
	return aead, err
}

func newVault(password *secret.SecretString) (*vault, error) {
	salt := make([]byte, saltSize)
	rand.Read(salt)
	aead, err := derive(password, salt, true)
	if err != nil {
		return nil, err
	}
	// Authenticate the v1 prefix, including its reserved zero byte, even
	// when the notebook contains no notes.
	prefix := append(append([]byte(vaultMagic), salt...), 0)
	header := append(prefix, aead.Seal(nil, nil, nil, prefix)...)
	return &vault{header: header, aead: aead}, nil
}

func validHeader(header []byte) bool {
	return len(header) == reservedIndex+1+gcmOverhead &&
		bytes.HasPrefix(header, []byte(vaultMagic)) && header[reservedIndex] == 0
}

func unlockVault(password *secret.SecretString, header []byte) (*vault, error) {
	if !validHeader(header) {
		return nil, errors.New("invalid or unsupported Dense Notes vault")
	}
	aead, err := derive(password, header[len(vaultMagic):reservedIndex], false)
	if err != nil {
		return nil, err
	}
	if _, err = aead.Open(nil, nil, header[reservedIndex+1:], header[:reservedIndex+1]); err != nil {
		return nil, errors.New("incorrect password or damaged notebook header")
	}
	return &vault{header: header, aead: aead}, nil
}

func (v *vault) seal(n Note) []byte {
	return v.sealNote(n.ID, encode(n))
}

func (v *vault) sealNote(id string, plain []byte) []byte {
	return v.aead.Seal([]byte(noteMagic), nil, plain, []byte(noteMagic+id+".md"))
}

func (v *vault) matches(n Note, data []byte) bool {
	stored, err := v.open(n.ID+".md", data)
	return err == nil && same(stored, n)
}

func (v *vault) open(file string, data []byte) (Note, error) {
	ciphertext, ok := bytes.CutPrefix(data, []byte(noteMagic))
	if !ok {
		return Note{}, fmt.Errorf("expected encrypted note %q", file)
	}
	plain, err := v.aead.Open(nil, nil, ciphertext, []byte(noteMagic+file))
	if err != nil {
		return Note{}, fmt.Errorf("cannot authenticate note %q", file)
	}
	defer clear(plain)
	return decode(file, plain)
}

// Other devices have independent random salts. Derive the shared branch
// key once per session, outside the lock used by the editor.
func (b *Book) remoteVault(header []byte) (*vault, error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errClosed
	}
	for _, v := range []*vault{b.vault, b.remote} {
		if v != nil && bytes.Equal(v.header, header) {
			b.mu.Unlock()
			return v, nil
		}
	}
	password := b.password
	b.mu.Unlock()
	v, err := unlockVault(password, header)
	if err != nil {
		return nil, fmt.Errorf("Git notebook: %w", err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errClosed
	}
	b.remote = v
	return v, nil
}

// NeedsSetup allows setup only in a new or empty notes directory.
// A missing header in a populated notebook requires recovery.
func NeedsSetup(dir string) (bool, error) {
	folder := filepath.Join(dir, "notes")
	info, err := os.Lstat(filepath.Join(folder, vaultFile))
	if errors.Is(err, os.ErrNotExist) {
		files, err := os.ReadDir(folder)
		if errors.Is(err, os.ErrNotExist) || err == nil && len(files) == 0 {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		return false, errors.New("missing notebook header, restore the matching notes/vault from an encrypted backup")
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("expected a regular notebook header")
	}
	return false, nil
}

func (b *Book) load(setup bool) error {
	needsSetup, err := NeedsSetup(b.dir)
	if err != nil {
		return err
	}
	if setup != needsSetup {
		return errors.New("notebook setup changed, reopen Dense Notes")
	}
	path := filepath.Join(b.Folder(), vaultFile)
	if setup {
		b.vault, err = newVault(b.password)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(b.Folder(), 0700); err != nil {
			return err
		}
		return atomicWrite(path, b.vault.header)
	}
	header, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	b.vault, err = unlockVault(b.password, header)
	if err != nil {
		return err
	}
	files, err := os.ReadDir(b.Folder())
	if err != nil {
		return err
	}
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		if !file.Type().IsRegular() {
			return fmt.Errorf("not a regular note: %s", name)
		}
		data, err := os.ReadFile(filepath.Join(b.Folder(), name))
		if err != nil {
			return err
		}
		n, err := b.vault.open(name, data)
		if err != nil {
			return err
		}
		b.notes[n.ID] = n
	}
	return nil
}
