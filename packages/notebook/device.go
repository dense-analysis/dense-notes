package notebook

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"dense.notes/packages/secret"
)

// This record belongs to one device and one exact notebook, never to the
// notes directory or a backup. New Git branches can have salts not yet known
// at enrollment, so saving only the current local AES key is insufficient.
const unlockRecord = "device.unlock"
const deviceDomain = "Dense Notes saved unlock\x00v1"

var errDevice = errors.New("saved unlock unavailable, enter your notebook password")

func deviceID(dir string, header []byte) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	id := sha256.New()
	id.Write([]byte(deviceDomain))
	id.Write(header)
	id.Write([]byte(abs))
	return fmt.Sprintf("%x", id.Sum(nil)), nil
}

// DeviceID scopes the credential entry without sending the notebook's path,
// password or actual key to the credential store as an identifier.
func DeviceID(dir string) (string, error) {
	setup, err := NeedsSetup(dir)
	if setup || err != nil {
		return "", err
	}
	header, err := os.ReadFile(filepath.Join(dir, "notes", vaultFile))
	if err != nil {
		return "", err
	}
	if !validHeader(header) {
		return "", errDevice
	}
	return deviceID(dir, header)
}

func deviceAEAD(key *secret.SecretString) (cipher.AEAD, error) {
	if key.Len() != 32 {
		return nil, errDevice
	}
	var block cipher.Block
	err := key.WithBytes(func(raw []byte) error { var e error; block, e = aes.NewCipher(raw); return e })
	if err != nil {
		return nil, errDevice
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// A fresh, random key protects the local record. Only the platform
// credential store receives the key and no user password is handed to it.
func (b *Book) enrollment() (string, *secret.SecretString, []byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return "", nil, nil, errClosed
	}
	id, err := deviceID(b.dir, b.vault.header)
	if err != nil {
		return "", nil, nil, err
	}
	key, err := secret.Build(32, func(dst []byte) error { _, err := rand.Read(dst); return err })
	if err != nil {
		return "", nil, nil, err
	}
	aead, err := deviceAEAD(key)
	var wrapped []byte
	if err == nil {
		err = b.password.WithBytes(func(raw []byte) error {
			wrapped = aead.Seal(nil, nil, raw, []byte(deviceDomain+id))
			return nil
		})
	}
	if err != nil {
		key.Destroy()
		return "", nil, nil, err
	}
	return id, key, wrapped, nil
}

// DeviceKey is for platforms that perform their own native keystore write.
// If it fails the caller removes the unusable record with ClearDeviceKey.
func (b *Book) DeviceKey() (*secret.SecretString, error) {
	_, key, wrapped, err := b.enrollment()
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(filepath.Join(b.dir, unlockRecord), wrapped); err != nil {
		key.Destroy()
		return nil, err
	}
	return key, nil
}

func (b *Book) ClearDeviceKey() error {
	err := os.Remove(filepath.Join(b.dir, unlockRecord))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func devicePassword(dir string, key *secret.SecretString) (*secret.SecretString, error) {
	id, err := DeviceID(dir)
	if id == "" || err != nil {
		return nil, errDevice
	}
	aead, err := deviceAEAD(key)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, unlockRecord)
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil, errDevice
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errDevice
	}
	if len(data) <= aead.Overhead() {
		return nil, errDevice
	}
	password, err := secret.Build(len(data)-aead.Overhead(), func(dst []byte) error {
		_, err := aead.Open(dst[:0], nil, data, []byte(deviceDomain+id))
		return err
	})
	if err != nil {
		return nil, errDevice
	}
	return password, nil
}

func OpenRemembered(dir string, key *secret.SecretString, upload Upload) (*Book, error) {
	password, err := devicePassword(dir, key)
	if err != nil {
		return nil, err
	}
	defer password.Destroy()
	// A saved credential can only open an existing, authenticated vault.
	return OpenApp(dir, password, false, upload)
}
