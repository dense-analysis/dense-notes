package mobile

import (
	"encoding/json"
	"testing"

	"dense.notes/packages/notebook"
)

type offline struct{}

func (offline) Upload(string, string) error { panic("unexpected upload") }

// Exercise the exact JSON boundary used by the Android picker. A stale picker
// must be rejected even if it requests valid IDs from the same conflict.
func TestConflictAcrossUnlock(t *testing.T) {
	dir := t.TempDir()
	const password = "Passphrase with 🍃 "
	open := func(setup bool) *Client {
		t.Helper()
		if need, err := NeedsSetup(dir); err != nil || need != setup {
			t.Fatalf("need setup = %v, error %v", need, err)
		}
		c, err := Open(dir, password, setup, offline{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	c := open(true)
	save := func(n notebook.Note, text string) notebook.Note {
		t.Helper()
		n.Text = text
		data, err := c.Save(encode(n))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(data), &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	start := save(notebook.New("maple"), "initial")
	a := save(start, "first")
	b := save(start, "second")
	c.Close()

	if other, err := Open(dir, "Passphrase with 🍃", false, offline{}); err == nil {
		other.Close()
		t.Fatal("accepted a different password")
	}
	c = open(false)
	versions := c.Conflicts(b.ID)
	keep := encode([]string{a.ID, b.ID})
	save(a, "third")
	for _, request := range [][2]string{{versions, keep}, {"[", keep}, {c.Conflicts(a.ID), "["}} {
		if c.Resolve(request[0], request[1]) == nil {
			t.Fatal("accepted stale or malformed picker data")
		}
	}
	if err := c.Resolve(c.Conflicts(a.ID), keep); err != nil {
		t.Fatal(err)
	}
	if c.Conflicts(a.ID) != "[]" || c.Note("All notes", a.ID) == "" || c.Note("All notes", b.ID) == "" {
		t.Fatal("kept versions missing or still linked")
	}
}
