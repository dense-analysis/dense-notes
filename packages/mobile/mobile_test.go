package mobile

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"slices"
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

type zipSink struct {
	bytes.Buffer
	chunks   int
	progress [][2]int64
	fail     error
}

func (s *zipSink) WriteChunk(data []byte) error {
	if len(data) > 32*1024 {
		return errors.New("unbounded mobile write")
	}
	s.chunks++
	if s.fail != nil {
		return s.fail
	}
	_, err := s.Write(data)
	return err
}

func (s *zipSink) Progress(done, total int64) {
	s.progress = append(s.progress, [2]int64{done, total})
}

func TestExportStream(t *testing.T) {
	c, err := Open(t.TempDir(), "mobile export test", true, offline{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	n := notebook.New("history")
	n.Trashed = true
	data := make([]byte, 160*1024)
	rand.Read(data)
	n.Text = base64.StdEncoding.EncodeToString(data)
	if _, err := c.Save(encode(n)); err != nil {
		t.Fatal(err)
	}

	sink := &zipSink{}
	if err := c.ExportPlaintext(sink); err != nil {
		t.Fatal(err)
	}
	if sink.chunks < 5 || !slices.Equal(sink.progress, [][2]int64{{0, 2}, {1, 2}, {2, 2}}) {
		t.Fatalf("writes %d, progress %v", sink.chunks, sink.progress)
	}
	z, err := zip.NewReader(bytes.NewReader(sink.Bytes()), int64(sink.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("notes/" + n.ID + ".md")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	body, err := io.ReadAll(f)
	if err != nil || !bytes.HasSuffix(body, []byte(n.Text)) {
		t.Fatal("incomplete plaintext export", err)
	}
	fail := errors.New("provider refused write")
	if err := c.ExportPlaintext(&zipSink{fail: fail}); !errors.Is(err, fail) {
		t.Fatalf("lost provider error: %v", err)
	}
}
