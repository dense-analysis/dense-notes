// Package mobile exposes the shared Go application to Android's native widgets.
package mobile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	densenotes "dense.notes"
	"dense.notes/packages/markdown"
	"dense.notes/packages/notebook"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

func Credits() string { return densenotes.Notice + "\n" + densenotes.License }

type Uploader interface {
	Upload(target, path string) error
}
type Client struct {
	book *notebook.Book
	dir  string
}

func Open(dir string, uploader Uploader) (*Client, error) {
	b, err := notebook.OpenApp(dir, uploader.Upload)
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

func (c *Client) Settings() string { return encode(c.book.Settings()) }
func (c *Client) Configure(data string) error {
	var s notebook.Settings
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		return err
	}
	if s.Repository != "" && s.Fingerprint == "" {
		return errors.New("enter a verified SHA256 SSH host fingerprint")
	}
	return c.book.Configure(s)
}

func (c *Client) ImportKey(data []byte) (string, error) {
	if _, err := ssh.ParsePrivateKey(data); err != nil {
		return "", errors.New("select an unencrypted SSH private key")
	}
	path := filepath.Join(c.dir, "identity-"+uuid.NewString())
	return path, os.WriteFile(path, data, 0600)
}

func (c *Client) RunNow()                       { c.book.Run() }
func (c *Client) Close()                        { c.book.Close() }
func Parse(source string) string                { return encode(markdown.Parse(source)) }
func Toggle(source string, offset int64) string { return markdown.Toggle(source, int(offset)) }
func Paste(plain, html string) string           { return markdown.Paste(plain, html) }
func Plain(source string) string                { return markdown.Plain(source) }
