package mobile

import (
	"encoding/json"

	"dense.notes/packages/notebook"
)

func (c *Client) Versions(id string) (string, error) {
	versions, err := c.book.Versions(id)
	if err != nil {
		return "", err
	}
	return encode(versions), nil
}

func (c *Client) RestoreVersion(data, revision string) (string, error) {
	var current notebook.Note
	if err := json.Unmarshal([]byte(data), &current); err != nil {
		return "", err
	}
	saved, err := c.book.RestoreVersion(current, revision)
	if err != nil {
		return "", err
	}
	return encode(saved), nil
}
