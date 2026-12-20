package notebook

import (
	"archive/zip"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
)

// ExportPlaintext is a one-time, user-requested export. The caller owns
// the destination, including close errors and cleanup of incomplete files.
// It is deliberately separate from the automatic encrypted backup worker.
func (b *Book) ExportPlaintext(dst io.Writer, progress func(done, total int)) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return errClosed
	}
	// Saves replace notes and clone their tags. Copying references to the
	// immutable strings and slices captures a consistent point in time
	// without copying bodies or blocking edits during compression.
	notes := slices.Collect(maps.Values(b.notes))
	v := b.vault
	b.mu.Unlock()
	if len(notes) == 0 {
		return errors.New("no notes to export")
	}
	slices.SortFunc(notes, func(a, b Note) int { return strings.Compare(a.ID, b.ID) })

	archive := zip.NewWriter(dst)
	chunk := make([]byte, 32*1024)
	for i, n := range notes {
		if progress != nil {
			progress(i, len(notes))
		}
		// IDs are canonical UUIDs, independent of duplicate titles or
		// path separators. The resulting folder can be opened as a legacy
		// notebook and encrypted with a new password.
		header := &zip.FileHeader{Name: "notes/" + n.ID + ".md", Method: zip.Deflate}
		header.SetMode(0600)
		entry, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		if _, err = entry.Write(frontMatter(n)); err != nil {
			return err
		}
		// Converting a whole Markdown string to []byte would allocate a
		// second copy of the largest note, even with a streaming ZIP.
		for text := n.Text; len(text) > 0; {
			count := copy(chunk, text)
			if _, err := entry.Write(chunk[:count]); err != nil {
				return err
			}
			text = text[count:]
		}
	}
	if err := b.writeImages(archive, notes, v, true); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if progress != nil {
		progress(len(notes), len(notes))
	}
	return nil
}
