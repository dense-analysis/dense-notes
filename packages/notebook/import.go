package notebook

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dense.notes/packages/markdown"
	"dense.notes/packages/pictures"
)

// ImportPrompt is the same offline conversion template on both clients.
// It contains no notebook data or user paths.
//
//go:embed import-prompt.txt
var ImportPrompt string

// ImportResult counts notes. Added includes the new conflict copies.
type ImportResult struct {
	Added, Skipped, Conflicts int
}

func (r ImportResult) String() string {
	msg := fmt.Sprintf("Added %d. Skipped %d unchanged.", r.Added, r.Skipped)
	if r.Conflicts != 0 {
		msg += fmt.Sprintf(" Conflicts to review: %d.", r.Conflicts)
	}
	return msg
}

// Notes stay in memory in the open notebook. Images are verified and
// encrypted one at a time. Bound both the ZIP index and the expanded data.
type importArchive struct {
	notes  []*zip.File
	images map[string]*zip.File
}

func inspectExport(src io.ReaderAt, size int64) (importArchive, error) {
	var files importArchive
	if src == nil || size <= 0 {
		return files, errors.New("choose a plaintext Dense Notes ZIP")
	}
	z, err := zip.NewReader(src, size)
	if err != nil {
		return files, fmt.Errorf("cannot open ZIP: %w", err)
	}
	if len(z.File) > 100_000 {
		return files, errors.New("more than 100,000 ZIP entries, split into smaller archives")
	}
	files.images = make(map[string]*zip.File)
	seen := make(map[string]bool)
	var textSize, imageSize uint64
	for _, f := range z.File {
		if seen[f.Name] {
			return files, errors.New("duplicate path in ZIP")
		}
		seen[f.Name] = true
		if f.Name == "notes/"+vaultFile {
			return files, errors.New("this ZIP contains an encrypted notebook, choose a plaintext export instead")
		}
		if f.Mode().IsDir() && f.UncompressedSize64 == 0 && (f.Name == "notes/" || f.Name == "notes/images/") {
			continue
		}
		path, ok := strings.CutPrefix(f.Name, "notes/")
		if !ok || !f.Mode().IsRegular() || f.Flags&1 != 0 {
			return files, errors.New("expected only regular, unencrypted files under notes/")
		}
		id, note := strings.CutSuffix(path, ".md")
		switch {
		case note && validID(id):
			if f.UncompressedSize64 > 64<<20 {
				return files, fmt.Errorf("%s exceeds the 64 MiB note limit", path)
			}
			files.notes = append(files.notes, f)
			textSize += f.UncompressedSize64
		case pictures.ValidPath(path):
			if f.UncompressedSize64 > pictures.MaxBytes {
				return files, fmt.Errorf("%s exceeds the 20 MiB image limit", path)
			}
			files.images[path] = f
			imageSize += f.UncompressedSize64
		default:
			return files, errors.New("expected notes/<uuid>.md and notes/images/<uuid>.<extension> only")
		}
	}
	if len(files.notes) == 0 {
		return files, errors.New("no notes found in ZIP")
	}
	if textSize > 256<<20 || imageSize > 8<<30 {
		return files, errors.New("split the ZIP into archives of at most 256 MiB of notes and 8 GiB of images")
	}
	return files, nil
}

// Read to EOF for ZIP size and checksum verification. Never expand a file
// beyond its checked size, even if the directory lies about the contents.
func readExportFile(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
	if err != nil {
		return nil, err
	}
	if uint64(len(data)) != f.UncompressedSize64 {
		return nil, zip.ErrFormat
	}
	return data, nil
}

// ImportPlaintext reads the export directly. Only encrypted files reach
// the staging directory. Keep ZIP reads, image decoding, and callbacks
// outside the notebook lock so the user can continue to edit.
func (b *Book) ImportPlaintext(src io.ReaderAt, size int64, progress func(done, total int)) (ImportResult, error) {
	var empty ImportResult
	v, err := b.sessionVault()
	if err != nil {
		return empty, err
	}
	files, err := inspectExport(src, size)
	if err != nil {
		return empty, err
	}
	stage, err := os.MkdirTemp(b.dir, ".import-")
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(stage)
	notes := make([]Note, 0, len(files.notes))
	needed := make(map[string]bool)
	now := time.Now().UnixMilli()
	for i, f := range files.notes {
		if progress != nil {
			progress(i, len(files.notes))
		}
		data, err := readExportFile(f)
		if err != nil {
			return empty, fmt.Errorf("read %s: %w", f.Name, err)
		}
		n, err := decode(filepath.Base(f.Name), data)
		if err != nil {
			return empty, err
		}
		const lastMillis = 253402300799999 // End of year 9999.
		if n.Created < 0 || n.Updated < 0 || n.Created > lastMillis || n.Updated > lastMillis {
			return empty, fmt.Errorf("expected Unix milliseconds in %s", f.Name)
		}
		if n.Updated == 0 {
			n.Updated = now
			if n.Created == 0 {
				n.Created = now
			}
		}
		// A note recovered from an old export must not immediately expire.
		n.TrashedAt = 0
		if n.Trashed {
			n.TrashedAt = now
		}
		for _, path := range markdown.Images(n.Text) {
			if files.images[path] == nil {
				return empty, fmt.Errorf("%s needs the missing file notes/%s", f.Name, path)
			}
			needed[path] = true
		}
		notes = append(notes, n)
	}
	if len(needed) != len(files.images) {
		return empty, errors.New("ZIP contains images with no matching note links")
	}
	images := make(map[string][sha256.Size]byte)
	for path, f := range files.images {
		raw, err := readExportFile(f)
		if err != nil {
			return empty, fmt.Errorf("read %s: %w", path, err)
		}
		ext, err := pictures.Validate(raw)
		if err != nil || !strings.HasSuffix(path, "."+ext) {
			return empty, fmt.Errorf("invalid image or extension: %s", path)
		}
		existing, err := b.Image(path)
		if err == nil {
			if !bytes.Equal(existing, raw) {
				return empty, fmt.Errorf("conflicting image contents: %s", path)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return empty, err
		}
		if err := atomicWrite(filepath.Join(stage, filepath.Base(path)), v.sealImage(path, raw)); err != nil {
			return empty, err
		}
		images[path] = sha256.Sum256(raw)
	}
	result, err := b.publishImport(stage, notes, images)
	if err == nil && progress != nil {
		progress(len(notes), len(notes))
	}
	return result, err
}

func stageNote(dir string, v *vault, n *Note) error {
	plain := encode(*n)
	defer clear(plain)
	n.Revision = revisionID(plain)
	return atomicWrite(filepath.Join(dir, n.ID+".md"), v.sealNote(n.ID, plain))
}

// Changing timestamps alone is not an edit. A retry may find the very
// same version under a new ID in the original note's conflict group.
func sameImportedEdit(n, other Note) bool {
	return n.Title == other.Title && n.Text == other.Text && slices.Equal(n.Tags, other.Tags) &&
		n.Pinned == other.Pinned && n.Archived == other.Archived && n.Trashed == other.Trashed
}

// Decide against the latest edits. Stage new ciphertext outside the
// notebook lock, then recheck before publishing. Reuse prepared files
// even if other notes changed while the batch was being written.
func (b *Book) publishImport(stage string, notes []Note, images map[string][sha256.Size]byte) (ImportResult, error) {
	prepared := make(map[string]Note)
	for {
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			return ImportResult{}, errClosed
		}
		v := b.vault
		groups := make(map[string][]Note)
		for _, n := range b.notes {
			if n.ConflictOf != "" {
				groups[n.ConflictOf] = append(groups[n.ConflictOf], n)
			}
		}
		var result ImportResult
		pending := make(map[string]Note)
		fresh := make([]Note, 0, len(notes))
		for _, n := range notes {
			id := n.ID
			old, exists := b.notes[id]
			if exists {
				group := old.groupID()
				if sameImportedEdit(n, old) || slices.ContainsFunc(groups[group], func(other Note) bool {
					return sameImportedEdit(n, other)
				}) {
					result.Skipped++
					continue
				}
				n.ConflictOf = group
				result.Conflicts++
			}
			// A prepared copy has a fresh UUID. If the original was
			// deleted while staging, install it with its own ID instead.
			if saved, ok := prepared[id]; ok && saved.ConflictOf == n.ConflictOf && (saved.ID != id) == exists {
				fresh = append(fresh, saved)
			} else {
				if exists {
					n.ID = NewID()
				}
				pending[id] = n
			}
		}
		if len(pending) == 0 {
			err := b.finishImport(stage, fresh, images)
			b.mu.Unlock()
			if err != nil {
				return ImportResult{}, err
			}
			result.Added = len(fresh)
			return result, nil
		}
		b.mu.Unlock()
		for original, n := range pending {
			if err := stageNote(stage, v, &n); err != nil {
				return ImportResult{}, err
			}
			prepared[original] = n
		}
	}
}

func (b *Book) finishImport(stage string, notes []Note, images map[string][sha256.Size]byte) error {
	paths := make([]string, 0, len(notes)+len(images))
	if len(images) > 0 {
		if _, err := b.imageDir(true); err != nil {
			return err
		}
	}
	// Git may have finished receiving an image during validation.
	for path, sum := range images {
		exists, err := b.imagePresent(path, sum)
		if err != nil {
			return err
		}
		if !exists {
			paths = append(paths, path)
		}
	}
	for _, n := range notes {
		paths = append(paths, n.ID+".md")
	}
	if err := b.installImport(stage, paths); err != nil {
		return err
	}
	for _, n := range notes {
		b.notes[n.ID] = n
	}
	if len(paths) != 0 {
		b.version++
		b.Run()
	}
	return nil
}

// Publish attachments first. Roll back only our own newly installed
// files if a later rename fails. No existing note is ever replaced.
func (b *Book) installImport(stage string, paths []string) error {
	for i, path := range paths {
		target := filepath.Join(b.Folder(), path)
		_, err := os.Lstat(target)
		switch {
		case errors.Is(err, os.ErrNotExist):
			err = os.Rename(filepath.Join(stage, filepath.Base(path)), target)
		case err == nil:
			err = fmt.Errorf("file already exists: %s", path)
		}
		if err != nil {
			for _, created := range paths[:i] {
				err = errors.Join(err, os.Remove(filepath.Join(b.Folder(), created)))
			}
			return err
		}
	}
	return nil
}
