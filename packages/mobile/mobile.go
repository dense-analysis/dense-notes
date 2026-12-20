// Package mobile exposes the shared Go application to Android's native widgets.
package mobile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"unicode/utf16"
	"unicode/utf8"

	densenotes "dense.notes"
	"dense.notes/packages/diagrams"
	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"dense.notes/packages/pictures"
	"dense.notes/packages/secret"
	"golang.org/x/crypto/ssh"
)

func Credits() string { return densenotes.Notice + "\n" + densenotes.License }

type Uploader interface {
	Upload(target, path string) error
}

// ExportSink receives an explicitly requested plaintext ZIP on the caller's
// worker thread. The document provider owns and closes the output stream.
type ExportSink interface {
	WriteChunk(data []byte) error
	Progress(done, total int64)
}

type exportWriter struct{ ExportSink }

func (w exportWriter) Write(p []byte) (int, error) {
	// Bound array copies across the mobile bridge, including large ZIP writes.
	written := 0
	for len(p) > 0 {
		n := min(32*1024, len(p))
		if err := w.WriteChunk(p[:n]); err != nil {
			return written, err
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

type Client struct {
	book *notebook.Book
	dir  string
}

func NeedsSetup(dir string) (bool, error) { return notebook.NeedsSetup(dir) }

// Open consumes and wipes the caller's UTF-8 password, including on failure.
func Open(dir string, password []byte, setup bool, uploader Uploader) (*Client, error) {
	p := secret.Take(password)
	defer p.Destroy()
	b, err := notebook.OpenApp(dir, p, setup, uploader.Upload)
	if err != nil {
		return nil, err
	}
	return &Client{b, dir}, nil
}

func encode(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func (c *Client) Status() string                 { return encode(c.book.Status()) }
func (c *Client) List(view, query string) string { return encode(c.book.List(view, query)) }
func (c *Client) Tags() string                   { return encode(c.book.Tags()) }
func (c *Client) Create(tags string) string      { return encode(notebook.New(notebook.ParseTags(tags)...)) }
func (c *Client) Note(view, id string) string {
	for _, n := range c.book.List(view, "") {
		if n.ID == id {
			return encode(n)
		}
	}
	return ""
}
func (c *Client) Save(data string) (string, error) {
	var n notebook.Note
	if err := json.Unmarshal([]byte(data), &n); err != nil {
		return "", err
	}
	saved, err := c.book.Save(n)
	if err != nil {
		return "", err
	}
	return encode(saved), nil
}
func (c *Client) DeleteNote(data string) error {
	var n notebook.Note
	if err := json.Unmarshal([]byte(data), &n); err != nil {
		return err
	}
	return c.book.Delete(n)
}

func (c *Client) Conflicts(id string) string { return encode(c.book.Conflicts(id)) }

func (c *Client) Resolve(versions, keep string) error {
	var notes []notebook.Note
	if err := json.Unmarshal([]byte(versions), &notes); err != nil {
		return err
	}
	var ids []string
	if err := json.Unmarshal([]byte(keep), &ids); err != nil {
		return err
	}
	return c.book.Resolve(notes, ids)
}

func (c *Client) ExportPlaintext(sink ExportSink) error {
	return c.book.ExportPlaintext(exportWriter{sink}, func(done, total int) {
		sink.Progress(int64(done), int64(total))
	})
}

func (c *Client) Settings() string { return encode(c.book.Settings()) }
func (c *Client) Configure(data string) error {
	var s notebook.Settings
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		return err
	}
	// The shared core manages host trust, including previously learned keys.
	s.Fingerprint = ""
	return c.book.Configure(s)
}

// ImportKey consumes and wipes the selected private key.
func (c *Client) ImportKey(data []byte) (string, error) {
	key := secret.Take(data)
	defer key.Destroy()
	path := filepath.Join(c.dir, "identity-"+notebook.NewID())
	err := key.WithBytes(func(pem []byte) error {
		if _, err := ssh.ParsePrivateKey(pem); err != nil {
			return errors.New("select an unencrypted SSH private key")
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(pem)
		if err = errors.Join(err, f.Close()); err != nil {
			os.Remove(path)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

func (c *Client) RunNow()                   { c.book.Run() }
func (c *Client) Close()                    { c.book.Close() }
func Paste(plain, html string) string       { return markdown.Paste(plain, html) }
func Plain(source string) string            { return markdown.Plain(source) }
func ChecklistSummary(source string) string { return markdown.ChecklistSummary(source) }

// Android's text and selection APIs use UTF-16 offsets. Share one lookup
// across all runs or cells, skipping the allocation for ASCII documents.
func utf16Offsets(source string) []int {
	if utf8.RuneCountInString(source) == len(source) {
		return nil
	}
	positions := make([]int, len(source)+1)
	count := 0
	for pos, r := range source {
		positions[pos] = count
		count += utf16.RuneLen(r)
	}
	positions[len(source)] = count
	return positions
}

func Parse(source string) string {
	blocks := markdown.Parse(source)
	positions := utf16Offsets(source)
	if positions == nil {
		return encode(blocks)
	}
	convert := func(runs []markdown.Run) {
		for i := range runs {
			runs[i].Start = positions[runs[i].Start]
		}
	}
	for i := range blocks {
		b := &blocks[i]
		b.Start, b.End, b.Offset = positions[b.Start], positions[b.End], positions[b.Offset]
		convert(b.Runs)
		for _, row := range b.Rows {
			for _, cell := range row {
				convert(cell)
			}
		}
	}
	return encode(blocks)
}

func byteOffset(source string, offset int64) int {
	for pos, r := range source {
		if offset <= 0 {
			return pos
		}
		offset -= int64(utf16.RuneLen(r))
	}
	return len(source)
}

func Toggle(source string, offset int64) string {
	return markdown.Toggle(source, byteOffset(source, offset))
}

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// Format returns the transformed source and the selection to restore.
func Format(source string, start, end int64, action string) string {
	return encodeEdit(markdown.Format(source, byteOffset(source, min(start, end)), byteOffset(source, max(start, end)), action))
}

func encodeEdit(edit markdown.Edit) string {
	first := utf16Length(edit.Text[:edit.Start])
	edit.End = first + utf16Length(edit.Text[edit.Start:edit.End])
	edit.Start = first
	return encode(edit)
}

func (c *Client) AddImage(data []byte) (string, error) { return c.book.AddImage(data) }

func (c *Client) Image(path string) ([]byte, error) {
	data, err := c.book.Image(path)
	if err != nil {
		return nil, err
	}
	return pictures.ThumbnailPNG(data, 3072)
}

func (c *Client) Thumbnail(path string) ([]byte, error) {
	data, err := c.book.Image(path)
	if err != nil {
		return nil, err
	}
	return pictures.ThumbnailPNG(data, 1024)
}

func InsertImage(source string, offset int64, path string) string {
	pos := byteOffset(source, offset)
	return encodeEdit(markdown.InsertImage(source, pos, pos, path))
}

func ResizeImage(source string, offset, width int64) string {
	return encodeEdit(markdown.ResizeImage(source, byteOffset(source, offset), int(width)))
}

// MoveImage takes the image and drop positions in the original UTF-16 text.
func MoveImage(source string, start, target int64) string {
	position := func(offset int64) int {
		at := byteOffset(source, offset)
		// A stale drag must not snap to the start, EOF or the other
		// side of a surrogate pair as an ordinary text selection can.
		if int64(utf16Length(source[:at])) != offset {
			return -1
		}
		return at
	}
	return encodeEdit(markdown.MoveImage(source, position(start), position(target)))
}

// ReadTable returns null when the source block needs the regular text editor.
func ReadTable(source string) string {
	t := markdown.ReadTable(source)
	if t == nil {
		return "null"
	}
	if positions := utf16Offsets(source); positions != nil {
		for _, row := range t.Starts {
			for i, pos := range row {
				row[i] = positions[pos]
			}
		}
	}
	return encode(t)
}

func TableEdit(source, action string, row, col int64, value string) string {
	t := markdown.ReadTable(source)
	if t == nil || !t.Apply(action, int(row), int(col), value) {
		return source
	}
	return t.Markdown()
}

func Diagram(source string) ([]byte, error) { return diagrams.PNG(source) }

func DeviceID(dir string) (string, error) { return notebook.DeviceID(dir) }

// DeviceKeySink wraps a borrowed device key using Android Keystore. A
// synchronous callback avoids gomobile's extra native copy of slice returns.
type DeviceKeySink interface {
	Wrap(key []byte) error
}

func (c *Client) DeviceKey(sink DeviceKeySink) error {
	key, err := c.book.DeviceKey()
	if err != nil {
		return err
	}
	defer key.Destroy()
	return key.WithBytes(sink.Wrap)
}

func (c *Client) ForgetDevice() error { return c.book.ClearDeviceKey() }

// OpenRemembered consumes and wipes the unwrapped device key.
func OpenRemembered(dir string, key []byte, uploader Uploader) (*Client, error) {
	k := secret.Take(key)
	defer k.Destroy()
	b, err := notebook.OpenRemembered(dir, k, uploader.Upload)
	if err != nil {
		return nil, err
	}
	return &Client{b, dir}, nil
}
