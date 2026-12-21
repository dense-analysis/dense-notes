package notebook

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"dense.notes/packages/pictures"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
)

// Only ciphertext crosses the LFS boundary. Git tracks a small pointer for
// each confirmed upload, or the encrypted blob directly when LFS is absent.
type imageLFS interface {
	upload(ctx context.Context, data []byte) error
	download(ctx context.Context, oid string, size int64) ([]byte, error)
}
type gitImage struct {
	hash plumbing.Hash
	lfs  bool
}

const lfsFilter = " filter=lfs diff=lfs merge=lfs -text\n"

var pointerRE = regexp.MustCompile("^version https://git-lfs[.]github[.]com/spec/v1\noid sha256:([a-f0-9]{64})\nsize ([1-9][0-9]{0,7})\n$")

func pointer(data []byte) []byte {
	return fmt.Appendf(nil, "version https://git-lfs.github.com/spec/v1\noid sha256:%x\nsize %d\n", sha256.Sum256(data), len(data))
}

func readImageTree(repo storage.Storer, tree plumbing.Hash) (map[string]gitImage, error) {
	files, err := object.GetTree(repo, tree)
	if err != nil {
		return nil, err
	}
	out := map[string]gitImage{}
	var attrs []byte
	for _, e := range files.Entries {
		path := "images/" + e.Name
		if e.Mode != filemode.Regular {
			return nil, errors.New("expected regular Git image file")
		}
		if e.Name == ".gitattributes" && attrs == nil {
			attrs, err = readBlob(repo, e.Hash)
			if err != nil {
				return nil, err
			}
			continue
		}
		if !pictures.ValidPath(path) || !out[path].hash.IsZero() {
			return nil, errors.New("invalid Git image path")
		}
		out[path] = gitImage{hash: e.Hash}
	}
	// Accept only the exact per-file rules written by Dense Notes. No filters,
	// hooks, host configuration or URLs from the repository are executed.
	for len(attrs) > 0 {
		line, remaining, ok := bytes.Cut(attrs, []byte(lfsFilter))
		path := "images/" + string(line)
		image, known := out[path]
		if !ok || !known || image.lfs {
			return nil, errors.New("invalid Git image attributes")
		}
		image.lfs = true
		out[path] = image
		attrs = remaining
	}
	return out, nil
}

func (img gitImage) load(ctx context.Context, repo storage.Storer, lfs imageLFS) ([]byte, error) {
	data, err := readBlob(repo, img.hash)
	if err != nil || !img.lfs {
		return data, err
	}
	if lfs == nil {
		return nil, errors.New("image requires GitHub LFS, local notes kept")
	}
	fields := pointerRE.FindSubmatch(data)
	if fields == nil {
		return nil, errors.New("invalid Git LFS pointer")
	}
	size, _ := strconv.ParseInt(string(fields[2]), 10, 64)
	if size > maxSealedImage {
		return nil, errors.New("Git LFS image too large")
	}
	body, err := lfs.download(ctx, string(fields[1]), size)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(data, pointer(body)) {
		return nil, errors.New("Git LFS object does not match its pointer")
	}
	return body, nil
}

// Hydrate images before merging notes. Retry partial downloads on the next
// sync. A failed authentication or transfer never publishes broken links.
func (b *Book) receiveImages(ctx context.Context, cache *gitCache, base, tip revision, lfs imageLFS) error {
	v := tip.vault
	if v == nil {
		v = cache.local
	}
	if v != cache.imageVault {
		cache.imageVault = v
		cache.received = make(map[string]gitImage)
		cache.uploaded = make(map[string]gitImage)
	}
	for path, img := range tip.images {
		if err := ctx.Err(); err != nil {
			return err
		}
		if base.images[path] == img || cache.received[path] == img {
			if info, err := os.Lstat(filepath.Join(b.Folder(), path)); err == nil && info.Mode().IsRegular() {
				continue
			}
		}
		data, err := img.load(ctx, cache.repo, lfs)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", path, err)
		}
		raw, err := tip.vault.openImage(path, data)
		if err != nil {
			return err
		}
		ext, err := pictures.Validate(raw)
		if err != nil || !strings.HasSuffix(path, "."+ext) {
			return fmt.Errorf("invalid Git image: %s", path)
		}
		old, err := b.Image(path)
		switch {
		case err == nil:
			if !bytes.Equal(old, raw) {
				return fmt.Errorf("conflicting image contents: %s", path)
			}
		case errors.Is(err, os.ErrNotExist):
			// Undo can reintroduce the same original with fresh encryption
			// or a different LFS pointer. If our local copy is missing,
			// compare against the authenticated original in the baseline.
			if prev, ok := base.images[path]; ok && prev != img {
				data, err := prev.load(ctx, cache.repo, lfs)
				if err != nil {
					return fmt.Errorf("fetch previous %s: %w", path, err)
				}
				old, err := base.vault.openImage(path, data)
				if err != nil {
					return err
				}
				if !bytes.Equal(old, raw) {
					return fmt.Errorf("conflicting image contents: %s", path)
				}
			}
			dir, err := b.imageDir(true)
			if err != nil {
				return err
			}
			if err := b.installGitImage(dir, path, raw, cache.local.sealImage(path, raw)); err != nil {
				return err
			}
		default:
			return err
		}
		cache.received[path] = img
	}
	return nil
}

func (b *Book) installGitImage(dir, path string, raw, sealed []byte) error {
	sum := sha256.Sum256(raw)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errClosed
	}
	if exists, err := b.imagePresent(path, sum); err != nil || exists {
		return err
	}
	return atomicWrite(filepath.Join(dir, filepath.Base(path)), sealed)
}

func (b *Book) imageTree(ctx context.Context, cache *gitCache, parent revision, paths []string, lfs imageLFS) (plumbing.Hash, error) {
	v := parent.vault
	if v == nil {
		v = cache.local
	}
	var entries []object.TreeEntry
	var attrs strings.Builder
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return plumbing.ZeroHash, err
		}
		img, ok := parent.images[path]
		if !ok {
			img, ok = cache.uploaded[path]
		}
		if !ok {
			data, err := b.readImage(path)
			if err != nil {
				return plumbing.ZeroHash, fmt.Errorf("read image %s: %w", path, err)
			}
			raw, err := cache.local.openImage(path, data)
			if err != nil {
				return plumbing.ZeroHash, err
			}
			if v != cache.local {
				data = v.sealImage(path, raw)
			}
			if lfs != nil {
				if err := lfs.upload(ctx, data); err == nil {
					img.lfs = true
					data = pointer(data)
				} else {
					// Do not publish an unconfirmed pointer. Skip repeated discovery
					// for the rest of this snapshot if LFS is unavailable.
					lfs = nil
				}
			}
			img.hash, err = putBlob(cache.repo, data)
			if err != nil {
				return plumbing.ZeroHash, err
			}
			if img.lfs {
				cache.uploaded[path] = img
			}
		}
		name := strings.TrimPrefix(path, "images/")
		if img.lfs {
			attrs.WriteString(name + lfsFilter)
		}
		entries = append(entries, object.TreeEntry{Name: name, Mode: filemode.Regular, Hash: img.hash})
	}
	if attrs.Len() > 0 {
		h, err := putBlob(cache.repo, []byte(attrs.String()))
		if err != nil {
			return plumbing.ZeroHash, err
		}
		entries = append(entries, object.TreeEntry{Name: ".gitattributes", Mode: filemode.Regular, Hash: h})
	}
	return putTree(cache.repo, entries)
}

func (r revision) checkImages() error {
	for _, path := range r.history.imagePaths(r.notes) {
		if _, ok := r.images[path]; !ok {
			return fmt.Errorf("missing Git image %s", path)
		}
	}
	return nil
}
