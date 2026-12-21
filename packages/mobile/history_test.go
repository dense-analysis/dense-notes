package mobile

import (
	"encoding/json"
	"testing"

	"dense.notes/packages/notebook"
)

func TestHistoryAcrossMobileBridge(t *testing.T) {
	dir := t.TempDir()
	open := func(setup bool) *Client {
		c, err := Open(dir, []byte("Mobile test password"), setup, offline{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	c := open(true)
	var n notebook.Note
	if err := json.Unmarshal([]byte(c.Create("Trips")), &n); err != nil {
		t.Fatal(err)
	}
	n.Title, n.Text = "Original", "📷"
	first, err := c.Save(encode(n))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Versions(n.ID); err != nil || got != "[]" {
		t.Fatal(got, err)
	}
	if err = json.Unmarshal([]byte(first), &n); err != nil {
		t.Fatal(err)
	}
	n.Pinned, n.Text = true, "Later"
	current, err := c.Save(encode(n))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	c = open(false)
	raw, err := c.Versions(n.ID)
	if err != nil || raw != "["+first+"]" {
		t.Fatal(raw, err)
	}
	var counts map[string]int
	if err = json.Unmarshal([]byte(c.Counts()), &counts); err != nil || counts["#Trips"] != 1 || counts["Pinned"] != 1 {
		t.Fatal(counts, err)
	}
	for _, bad := range []string{first, "{}", "{"} {
		if _, err = c.RestoreVersion(bad, n.Revision); err == nil {
			t.Fatal("accepted malformed or stale note")
		}
	}
	restored, err := c.RestoreVersion(current, n.Revision)
	if err != nil {
		t.Fatal(err)
	}
	var result notebook.Note
	if err = json.Unmarshal([]byte(restored), &result); err != nil || result.Text != "📷" || result.Pinned || result.ID != n.ID || result.Revision == n.Revision {
		t.Fatal(result, err)
	}
}
