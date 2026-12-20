package notebook

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Version 1 fixes the KDF parameters, so untrusted input cannot request
// arbitrary memory or CPU costs. NULs tell Git to treat these files as binary.
const (
	vaultFile   = "vault"
	vaultMagic  = "Dense Notes\x00v1"
	noteMagic   = "Dense Note\x00v1"
	saltSize    = 16
	stateIndex  = len(vaultMagic) + saltSize
	gcmOverhead = 12 + 16 // Random nonce and authentication tag.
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

func derive(password, salt []byte) (cipher.AEAD, error) {
	// RFC 9106, section 4, second recommended Argon2id profile.
	key := argon2.IDKey(password, salt, 3, 64*1024, 4, 32)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func newVault(password []byte) (*vault, error) {
	if !utf8.Valid(password) || utf8.RuneCount(password) < 12 || len(bytes.TrimSpace(password)) == 0 {
		return nil, errors.New("choose a password of at least 12 characters")
	}
	salt := make([]byte, saltSize)
	rand.Read(salt)
	aead, err := derive(password, salt)
	if err != nil {
		return nil, err
	}
	v := &vault{header: append([]byte(vaultMagic), salt...), aead: aead}
	v.header = v.makeHeader(true)
	return v, nil
}

// The header authenticates the version, salt and migration state even with
// zero notes. There is no stored password or wrapped key.
func (v *vault) makeHeader(migrating bool) []byte {
	prefix := bytes.Clone(v.header[:len(vaultMagic)+saltSize])
	if migrating {
		prefix = append(prefix, 1)
	} else {
		prefix = append(prefix, 0)
	}
	return append(prefix, v.aead.Seal(nil, nil, nil, prefix)...)
}

func unlockVault(password, header []byte) (*vault, error) {
	if len(header) != stateIndex+1+gcmOverhead || !bytes.HasPrefix(header, []byte(vaultMagic)) || header[stateIndex] > 1 {
		return nil, errors.New("invalid or unsupported Dense Notes vault")
	}
	aead, err := derive(password, header[len(vaultMagic):stateIndex])
	if err != nil {
		return nil, err
	}
	if _, err = aead.Open(nil, nil, header[stateIndex+1:], header[:stateIndex+1]); err != nil {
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
	password := bytes.Clone(b.password)
	b.mu.Unlock()
	defer clear(password)
	v, err := unlockVault(password, header)
	if err != nil {
		return nil, fmt.Errorf("Git notebook: %w", err)
	}
	if v.header[stateIndex] != 0 {
		return nil, errors.New("incomplete Git notebook migration")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errClosed
	}
	b.remote = v
	return v, nil
}

// NeedsSetup never creates a directory or changes a notebook. The caller
// must explicitly request setup, which also covers older plaintext files.
func NeedsSetup(dir string) (bool, error) {
	info, err := os.Lstat(filepath.Join(dir, "notes", vaultFile))
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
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
	} else {
		var data []byte
		data, err = os.ReadFile(path)
		if err == nil {
			b.vault, err = unlockVault(b.password, data)
		}
	}
	if err != nil {
		return err
	}
	migrating := setup || b.vault.header[stateIndex] == 1
	if setup {
		if err := os.MkdirAll(b.Folder(), 0700); err != nil {
			return err
		}
	}
	files, err := os.ReadDir(b.Folder())
	if err != nil {
		return err
	}
	var legacy []Note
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
		var n Note
		if migrating && bytes.HasPrefix(data, []byte("---")) {
			n, err = decode(name, data)
			legacy = append(legacy, n)
		} else if setup {
			return fmt.Errorf("cannot migrate %q, check the file or restore the matching notes/vault", name)
		} else {
			n, err = b.vault.open(name, data)
		}
		if err != nil {
			return err
		}
		b.notes[n.ID] = n
	}
	if !migrating {
		return nil
	}
	images, err := b.checkImages(setup)
	if err != nil {
		return err
	}

	// Validate everything before making changes. A crash leaves an
	// authenticated marker and individually readable old or new files.
	if setup {
		if err := atomicWrite(path, b.vault.header); err != nil {
			return err
		}
	}
	for _, n := range legacy {
		if err := b.write(n); err != nil {
			return err
		}
	}
	for _, path := range images {
		raw, err := b.readImage(path)
		if err != nil {
			return err
		}
		if err = atomicWrite(filepath.Join(b.Folder(), path), b.vault.sealImage(path, raw)); err != nil {
			return err
		}
	}
	if err := discardOldTemps(b.Folder(), `^\.save-[0-9]{1,10}$`, "---\n{\"ID\":\""); err != nil {
		return err
	}
	if err := discardOldTemps(b.dir, `^\.backup-[0-9]{1,10}\.zip$`, "PK\x03\x04"); err != nil {
		return err
	}
	if err := migrateGitCaches(b.dir); err != nil {
		return err
	}
	b.vault.header = b.vault.makeHeader(false)
	return atomicWrite(path, b.vault.header)
}

// An interrupted pre-upgrade save or upload can leave a plaintext scratch
// file behind. Apply the old writer's deferred cleanup only to its reserved
// os.CreateTemp names, after validating and converting the durable copies.
func discardOldTemps(dir, pattern, prefix string) error {
	match := regexp.MustCompile(pattern)
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if !file.Type().IsRegular() || !match.MatchString(file.Name()) {
			continue
		}
		path := filepath.Join(dir, file.Name())
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		header, err := io.ReadAll(io.LimitReader(f, 80))
		f.Close()
		if err != nil {
			return err
		}
		// An old backup starts with a local ZIP entry for notes/<uuid>.md.
		if strings.HasPrefix(string(header), prefix) &&
			(!strings.HasSuffix(path, ".zip") || len(header) >= 75 &&
				string(header[30:36]) == "notes/" && validID(string(header[36:72])) &&
				string(header[72:75]) == ".md") {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}
