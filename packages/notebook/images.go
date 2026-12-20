package notebook

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"dense.notes/packages/markdown"
	"dense.notes/packages/pictures"
	"github.com/google/uuid"
)

const imageMagic = "Dense Image\x00v1"
const maxSealedImage = pictures.MaxBytes + 128

func (v *vault) sealImage(path string, raw []byte) []byte {
	return v.aead.Seal([]byte(imageMagic), nil, raw, []byte(imageMagic+path))
}

func (v *vault) openImage(path string, data []byte) ([]byte, error) {
	body, ok := bytes.CutPrefix(data, []byte(imageMagic))
	if ok && len(data) <= maxSealedImage {
		raw, err := v.aead.Open(nil, nil, body, []byte(imageMagic+path))
		if err == nil {
			return raw, nil
		}
	}
	return nil, fmt.Errorf("cannot authenticate %s", path)
}

func (b *Book) imageVault() (*vault, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errClosed
	}
	return b.vault, nil
}

func (b *Book) imageDir(create bool) (string, error) {
	dir := filepath.Join(b.Folder(), "images")
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", errors.New("expected a regular image directory")
	}
	return dir, nil
}

// AddImage persists an immutable, randomly named attachment before returning a
// link to the editor. Its original name and source path never enter the note.
func (b *Book) AddImage(data []byte) (string, error) {
	ext, err := pictures.Validate(data)
	if err != nil {
		return "", err
	}
	v, err := b.imageVault()
	if err != nil {
		return "", err
	}
	dir, err := b.imageDir(true)
	if err != nil {
		return "", err
	}
	name := uuid.NewString() + "." + ext
	path := "images/" + name
	if err := atomicWrite(filepath.Join(dir, name), v.sealImage(path, data)); err != nil {
		return "", err
	}
	return path, nil
}

func (b *Book) readImage(path string) ([]byte, error) {
	if !pictures.ValidPath(path) {
		return nil, errors.New("invalid image link")
	}
	dir, err := b.imageDir(false)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, filepath.Base(path))
	info, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSealedImage {
		return nil, errors.New("invalid image file")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data := make([]byte, info.Size())
	_, err = io.ReadFull(f, data)
	return data, err
}

func (b *Book) Image(path string) ([]byte, error) {
	v, err := b.imageVault()
	if err != nil {
		return nil, err
	}
	data, err := b.readImage(path)
	if err != nil {
		return nil, err
	}
	return v.openImage(path, data)
}

// Validate a plaintext export or an interrupted conversion one file at a
// time. Only after the entire preflight succeeds is the marker written.
func (b *Book) checkImages(setup bool) ([]string, error) {
	dir, err := b.imageDir(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var plain []string
	for _, entry := range files {
		name := entry.Name()
		if name == ".gitattributes" || strings.HasPrefix(name, ".save-") {
			continue
		}
		path := "images/" + name
		data, err := b.readImage(path)
		if err != nil {
			return nil, err
		}
		if bytes.HasPrefix(data, []byte(imageMagic)) && !setup {
			if _, err = b.vault.openImage(path, data); err != nil {
				return nil, err
			}
			continue
		}
		ext, err := pictures.Validate(data)
		if err != nil || !strings.HasSuffix(name, "."+ext) {
			return nil, fmt.Errorf("cannot migrate %s, check the file or restore notes/vault", path)
		}
		plain = append(plain, path)
	}
	return plain, nil
}

// Snapshot references include archived, conflicting and trashed notes. Images
// are immutable so an edit during export cannot replace an earlier version.
func imagePaths(notes []Note) []string {
	paths := map[string]bool{}
	for _, note := range notes {
		for _, path := range markdown.Images(note.Text) {
			paths[path] = true
		}
	}
	return slices.Sorted(maps.Keys(paths))
}

func (b *Book) writeImages(w *zip.Writer, notes []Note, plaintext bool) error {
	for _, path := range imagePaths(notes) {
		data, err := b.readImage(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		v, err := b.imageVault()
		if err != nil {
			return err
		}
		raw, err := v.openImage(path, data)
		if err != nil {
			return err
		}
		if plaintext {
			data = raw
		}
		h := &zip.FileHeader{Name: "notes/" + path, Method: zip.Store}
		h.SetMode(0600)
		entry, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		for len(data) > 0 {
			n := min(len(data), 32*1024)
			if _, err := entry.Write(data[:n]); err != nil {
				return err
			}
			data = data[n:]
		}
	}
	return nil
}
