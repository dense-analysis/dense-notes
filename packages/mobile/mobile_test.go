package mobile

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
	"dense.notes/packages/secret"
	"golang.org/x/crypto/ssh"
)

func checkWiped(t *testing.T, data []byte) {
	t.Helper()
	if len(data) == 0 || !bytes.Equal(data, make([]byte, len(data))) {
		t.Fatal("mobile input was not wiped")
	}
}

func TestSearchNotes(t *testing.T) {
	c, err := Open(t.TempDir(), []byte("mobile search test"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	title := notebook.New()
	title.Title = "Oslo ferry timetable"
	split := notebook.New("Oslo")
	split.Title, split.Text, split.Pinned = "Ferry tickets", "Check the timetable", true
	for _, n := range []notebook.Note{title, split} {
		if _, err := c.Save(encode(n)); err != nil {
			t.Fatal(err)
		}
	}

	var rows []struct{ Title string }
	if err := json.Unmarshal([]byte(c.List("All notes", "oslo ferry timetable")), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Title != title.Title || rows[1].Title != split.Title {
		t.Fatalf("expected the exact title before the pinned match across fields, got %v", rows)
	}
}

func TestImportKeyWipesInput(t *testing.T) {
	c := Client{dir: t.TempDir()}
	invalid := []byte("private fixture with no header")
	if path, err := c.ImportKey(invalid); err == nil || path != "" || strings.Contains(err.Error(), "fixture") {
		t.Fatal("invalid private key accepted or included in error")
	}
	checkWiped(t, invalid)
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "test")
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(block)
	input := bytes.Clone(data)
	path, err := c.ImportKey(input)
	if err != nil {
		t.Fatal(err)
	}
	checkWiped(t, input)
	if body, err := os.ReadFile(path); err != nil || !bytes.Equal(body, data) || filepath.Dir(path) != c.dir {
		t.Fatal("private key did not round trip")
	}
	if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatal("unexpected key permissions")
	}
	c.dir = path // A regular file cannot hold another imported key.
	if path, err = c.ImportKey(data); err == nil || path != "" {
		t.Fatal("accepted failed key write")
	}
	checkWiped(t, data)
}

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
		input := []byte(password)
		c, err := Open(dir, input, setup)
		checkWiped(t, input)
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

	wrong := []byte("Passphrase with 🍃")
	if other, err := Open(dir, wrong, false); err == nil {
		other.Close()
		t.Fatal("accepted a different password")
	}
	checkWiped(t, wrong)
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
	c, err := Open(t.TempDir(), []byte("mobile export test"), true)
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

func TestFormatUTF16(t *testing.T) {
	for _, tc := range []struct {
		source, action string
		start, end     int64
		want           string
		from, to       int
	}{
		{"🍃 café", "bold", 7, 3, "🍃 **café**", 5, 9},
		{"- [x] 🍃", "enter", 8, 8, "- [x] 🍃\n- [ ] ", 15, 15},
		{"🍃\n- [ ] ", "enter", 9, 9, "🍃\n- [ ] \n- [ ] ", 16, 16},
		{"🍃\n- [ ] ", "sourceEnter", 9, 9, "🍃\n", 3, 3},
		{"🍃\n\n1.", "enter", 6, 6, "🍃\n\n1.\n2. ", 10, 10},
	} {
		var edit struct {
			Text       string
			Start, End int
		}
		data := Format(tc.source, tc.start, tc.end, tc.action)
		if err := json.Unmarshal([]byte(data), &edit); err != nil || edit.Text != tc.want || edit.Start != tc.from || edit.End != tc.to {
			t.Errorf("%s returned %s, error %v", tc.action, data, err)
		}
	}
	if got := Toggle("🍃\n- [ ] Book", 6); got != "🍃\n- [x] Book" {
		t.Errorf("toggle at UTF-16 position returned %q", got)
	}
}

func TestEmptyListUTF16(t *testing.T) {
	var blocks []struct {
		Kind, Marker       string
		Start, End, Prefix int
	}
	if err := json.Unmarshal([]byte(Parse("🍃\n\n9)\n10) ")), &blocks); err != nil || len(blocks) != 3 {
		t.Fatal("missing empty list items", blocks, err)
	}
	if blocks[1].Kind != "item" || blocks[1].Marker != "9)" || blocks[1].Start != 4 ||
		blocks[1].Prefix != 2 || blocks[1].End != 6 ||
		blocks[2].Kind != "item" || blocks[2].Marker != "10)" || blocks[2].Start != 7 ||
		blocks[2].Prefix != 4 || blocks[2].End != 11 {
		t.Fatal("incorrect UTF-16 marker offsets", blocks)
	}
}

func TestTableUTF16(t *testing.T) {
	source := "| 🍃 | café |\n| --- | --- |\n| 月 | 2 |"
	read := func(data string) ([][]string, [][]int) {
		t.Helper()
		var table struct {
			Cells  [][]string
			Starts [][]int
		}
		if err := json.Unmarshal([]byte(ReadTable(data)), &table); err != nil || len(table.Cells) < 2 || len(table.Starts) != len(table.Cells) {
			t.Fatal("invalid table", data, err)
		}
		return table.Cells, table.Starts
	}
	cells, starts := read(source)
	if cells[0][1] != "café" || starts[0][1] != 7 || starts[1][0] != 30 {
		t.Fatal(cells, starts)
	}
	updated := TableEdit(source, "addRow", 0, 1, "")
	updated = TableEdit(updated, "set", 1, 1, "a|b")
	cells, _ = read(updated)
	if len(cells) != 3 || cells[1][1] != "a|b" || cells[2][0] != "月" {
		t.Fatal(cells)
	}
	if ReadTable("plain") != "null" || TableEdit(source, "removeColumn", 0, 4, "") != source {
		t.Fatal("invalid edit changed source")
	}
}

// A formatted edit must survive an encrypted restart and still give other
// Markdown readers a usable table and checklist in a plaintext export.
func TestEditedMarkdownRoundTrip(t *testing.T) {
	const password = "offline trip checklist"
	dir := t.TempDir()
	c, err := Open(dir, []byte(password), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	table := Paste("", "<table><tr><th>Stop</th><th>Time</th></tr><tr><td><em>Port</em></td><td>12:30</td></tr></table>")
	table = TableEdit(table, "set", 1, 1, "12:45")
	table = TableEdit(table, "addRow", 1, 0, "")
	table = TableEdit(table, "set", 2, 0, "Shop | Café")
	if !strings.Contains(table, `Shop \| Café`) || !strings.Contains(table, "12:45") || !strings.Contains(table, "Port") {
		t.Fatalf("lost a table cell in %q", table)
	}
	var task struct{ Text string }
	const first = "- [x] Book"
	if err := json.Unmarshal([]byte(Format(first, int64(len(first)), int64(len(first)), "enter")), &task); err != nil {
		t.Fatal(err)
	}
	n := notebook.New("travel")
	n.Text = task.Text + "Pack\n\n" + table
	if _, err := c.Save(encode(n)); err != nil {
		t.Fatal(err)
	}
	c.Close()

	p := secret.New([]byte(password))
	book, err := notebook.Open(dir, p, false)
	p.Destroy()
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	notes := book.List("All notes", "Shop")
	if len(notes) != 1 || notes[0].Text != n.Text || ChecklistSummary(notes[0].Text) != "1 of 2 checked" {
		t.Fatal("edited Markdown did not survive restart")
	}
	var data bytes.Buffer
	if err := book.ExportPlaintext(&data, nil); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(archive, "notes/"+n.ID+".md")
	if err != nil || !bytes.HasSuffix(body, []byte(n.Text)) {
		t.Fatal("export lost edited Markdown", err)
	}
}

type wrappedKey struct{ key []byte }

func (w *wrappedKey) Wrap(key []byte) error {
	w.key = bytes.Clone(key)
	return nil
}

func TestDeviceKeyRestart(t *testing.T) {
	dir := t.TempDir()
	const password = "  密碼 device unlock 🔐 "
	c, err := Open(dir, []byte(password), true)
	if err != nil {
		t.Fatal(err)
	}
	id, err := DeviceID(dir)
	if err != nil || id == "" {
		t.Fatal("no device identifier", err)
	}
	data, err := c.Save(encode(notebook.New("offline")))
	if err != nil {
		t.Fatal(err)
	}
	var saved wrappedKey
	if err := c.DeviceKey(&saved); err != nil || len(saved.key) != 32 {
		t.Fatal("unable to remember", err)
	}
	c.Close()
	key := bytes.Clone(saved.key)
	c, err = OpenRemembered(dir, key)
	checkWiped(t, key)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if !strings.Contains(c.List("All notes", ""), data) {
		t.Fatal("lost note on automatic unlock")
	}
	if err := c.ForgetDevice(); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if _, err := OpenRemembered(dir, saved.key); err == nil {
		t.Fatal("saved key still opened forgotten notebook")
	}
	checkWiped(t, saved.key)
}
