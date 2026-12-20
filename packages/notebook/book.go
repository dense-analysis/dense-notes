// Package notebook is shared by the native desktop and Android applications.
package notebook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Note struct {
	ID       string
	Title    string
	Text     string
	Tags     []string
	Created  int64
	Updated  int64
	Pinned   bool
	Archived bool
	Trashed  bool
}

type Settings struct {
	Repository  string
	Branch      string
	KeyPath     string
	Fingerprint string
	Drive       string
}

type Book struct {
	mu         sync.Mutex
	dir        string
	settings   Settings
	notes      map[string]Note
	version    int64
	git, drive *job
	unlock     func() error
	closed     bool
}

func Open(dir string) (*Book, error) {
	b := &Book{dir: dir, notes: make(map[string]Note), settings: Settings{Branch: "main"}, git: newJob(), drive: newJob()}
	if err := os.MkdirAll(b.Folder(), 0700); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		if err = json.Unmarshal(data, &b.settings); err != nil {
			return nil, fmt.Errorf("settings: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	files, err := os.ReadDir(b.Folder())
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".md") {
			continue
		}
		if !file.Type().IsRegular() {
			return nil, fmt.Errorf("not a regular note: %s", file.Name())
		}
		data, err := os.ReadFile(filepath.Join(b.Folder(), file.Name()))
		if err != nil {
			return nil, err
		}
		n, err := decode(file.Name(), data)
		if err != nil {
			return nil, err
		}
		b.notes[n.ID] = n
	}
	return b, nil
}

func (b *Book) Folder() string { return filepath.Join(b.dir, "notes") }

func (b *Book) Settings() Settings {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.settings
}

func (b *Book) Configure(s Settings) error {
	s.Repository = strings.TrimSpace(s.Repository)
	s.Fingerprint = strings.TrimSpace(s.Fingerprint)
	s.Drive = strings.TrimSpace(s.Drive)
	s.Branch = strings.TrimSpace(s.Branch)
	if s.Branch == "" {
		s.Branch = "main"
	}
	if s.Drive != "" && !driveName.MatchString(s.Drive) && !strings.HasPrefix(s.Drive, "content://") {
		return errors.New("enter a Google Drive remote name without a colon or path")
	}
	if err := validate(s); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(b.dir, "settings.json"), data); err != nil {
		return err
	}
	b.settings = s
	b.Run()
	return nil
}

// Files contain one JSON mapping (valid YAML) as front matter, then the original Markdown.
func encode(n Note) []byte {
	// Shadow the body field so the note text appears only below the header.
	data, _ := json.Marshal(struct {
		Note
		Text string `json:",omitempty"`
	}{Note: n})
	return []byte("---\n" + string(data) + "\n---\n" + n.Text)
}

func validID(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u.String() == id
}

func decode(file string, data []byte) (Note, error) {
	var n Note
	lines := bytes.SplitN(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), 4)
	if !utf8.Valid(data) || len(lines) != 4 || string(lines[0]) != "---" || string(lines[2]) != "---" ||
		json.Unmarshal(lines[1], &n) != nil || !validID(n.ID) || file != n.ID+".md" {
		return Note{}, fmt.Errorf("invalid Dense Notes file %q", file)
	}
	n.Text = string(lines[3])
	return n, nil
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".save-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (b *Book) write(n Note) error {
	if !validID(n.ID) {
		return errors.New("invalid note ID")
	}
	if err := atomicWrite(filepath.Join(b.Folder(), n.ID+".md"), encode(n)); err != nil {
		return err
	}
	n.Tags = slices.Clone(n.Tags)
	b.notes[n.ID] = n
	b.version++
	return nil
}

func New(tags ...string) Note {
	return Note{ID: uuid.NewString(), Created: time.Now().UnixMilli(), Tags: tags}
}

func (n Note) Name() string {
	if strings.TrimSpace(n.Title) == "" {
		return "Untitled"
	}
	return n.Title
}

func conflict(n Note) Note {
	n.ID = uuid.NewString()
	n.Title = n.Name() + " (conflict copy)"
	n.Trashed, n.Archived = false, false
	n.Updated = time.Now().UnixMilli()
	return n
}

func (b *Book) Save(n Note) (Note, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !validID(n.ID) {
		return n, errors.New("invalid note ID")
	}
	// A fetch may have completed between the last redraw and this keystroke.
	if old := b.notes[n.ID]; old.Updated != n.Updated {
		n = conflict(n)
	}
	n.Updated = max(n.Updated+1, time.Now().UnixMilli())
	if err := b.write(n); err != nil {
		return n, err
	}
	b.git.notify(false)
	b.drive.notify(false)
	return n, nil
}

func (b *Book) remove(id string) error {
	if !validID(id) {
		return errors.New("invalid note ID")
	}
	if err := os.Remove(filepath.Join(b.Folder(), id+".md")); err != nil {
		return err
	}
	delete(b.notes, id)
	b.version++
	return nil
}

func (b *Book) Delete(n Note) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	old := b.notes[n.ID]
	if !old.Trashed || old.Updated != n.Updated {
		return errors.New("refresh the trash before deleting")
	}
	if err := b.remove(n.ID); err != nil {
		return err
	}
	b.git.notify(false)
	b.drive.notify(false)
	return nil
}

func (b *Book) snapshot() map[string]Note {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.notes)
}

func (b *Book) List(view, query string) []Note {
	notes := []Note{}
	q := strings.ToLower(strings.TrimSpace(query))
	for _, n := range b.snapshot() {
		show := !n.Trashed && !n.Archived
		switch view {
		case "Trash":
			show = n.Trashed
		case "Archived":
			show = n.Archived && !n.Trashed
		case "Pinned":
			show = show && n.Pinned
		case "Untagged":
			show = show && len(n.Tags) == 0
		case "All notes":
		default:
			show = show && slices.Contains(n.Tags, strings.TrimPrefix(view, "#"))
		}
		if show && (q == "" || strings.Contains(strings.ToLower(n.Title+"\n"+n.Text+"\n"+strings.Join(n.Tags, " ")), q)) {
			n.Tags = slices.Clone(n.Tags)
			notes = append(notes, n)
		}
	}
	sort.Slice(notes, func(i, j int) bool {
		if notes[i].Pinned != notes[j].Pinned {
			return notes[i].Pinned
		}
		if notes[i].Updated == notes[j].Updated {
			return notes[i].ID < notes[j].ID
		}
		return notes[i].Updated > notes[j].Updated
	})
	return notes
}

func (b *Book) Tags() []string {
	tags := map[string]bool{}
	for _, n := range b.List("All notes", "") {
		for _, t := range n.Tags {
			tags[t] = true
		}
	}
	return append([]string{}, slices.Sorted(maps.Keys(tags))...)
}

func ParseTags(input string) []string {
	var tags []string
	for t := range strings.SplitSeq(input, ",") {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	return tags
}
