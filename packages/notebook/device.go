package notebook

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	if len(header) != stateIndex+1+gcmOverhead || !bytes.HasPrefix(header, []byte(vaultMagic)) || header[stateIndex] != 0 {
		return "", errDevice
	}
	return deviceID(dir, header)
}

func deviceAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errDevice
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errDevice
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// A fresh, random key protects the local record. Only the platform
// credential store receives the key and no user password is handed to it.
func (b *Book) enrollment() (string, []byte, []byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return "", nil, nil, errClosed
	}
	id, err := deviceID(b.dir, b.vault.header)
	if err != nil {
		return "", nil, nil, err
	}
	key := make([]byte, 32)
	rand.Read(key)
	aead, err := deviceAEAD(key)
	if err != nil {
		return "", nil, nil, err
	}
	wrapped := aead.Seal(nil, nil, b.password, []byte(deviceDomain+id))
	return id, key, wrapped, nil
}

// DeviceKey is for platforms that perform their own native keystore write.
// If it fails the caller removes the unusable record with ClearDeviceKey.
func (b *Book) DeviceKey() ([]byte, error) {
	_, key, wrapped, err := b.enrollment()
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(filepath.Join(b.dir, unlockRecord), wrapped); err != nil {
		clear(key)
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

func devicePassword(dir string, key []byte) ([]byte, error) {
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
	password, err := aead.Open(nil, nil, data, []byte(deviceDomain+id))
	if err != nil {
		return nil, errDevice
	}
	return password, nil
}

func OpenRemembered(dir string, key []byte, upload Upload) (*Book, error) {
	password, err := devicePassword(dir, key)
	if err != nil {
		return nil, err
	}
	defer clear(password)
	// Use normal vault authentication. Never set up or convert a notebook
	// based on a credential retrieved from another session.
	return openApp(dir, password, false, upload)
}
