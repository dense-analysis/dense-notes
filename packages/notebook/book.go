// Package notebook is shared by the native desktop and Android applications.
package notebook

import (
	"bytes"
	"crypto/sha256"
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

	"dense.notes/packages/secret"
)

var errClosed = errors.New("notebook closed")

type Note struct {
	ConflictOf  string `json:",omitempty"`
	HasConflict bool   `json:",omitempty"` // Derived for the UI, never persisted.
	Revision    string `json:",omitempty"` // Version the editor opened, never persisted.
	ID          string
	Title       string
	Text        string
	Tags        []string
	Created     int64
	Updated     int64
	Pinned      bool
	Archived    bool
	Trashed     bool
	TrashedAt   int64 `json:",omitempty"` // Unix milliseconds, cleared on restore.
}

const (
	DefaultTrashDays = 30
	MinTrashDays     = 1
)

type Settings struct {
	Repository  string
	Branch      string
	KeyPath     string
	Fingerprint string `json:",omitempty"` // Trusted host pin from earlier versions.
	Drive       string
	TrashDays   int
}

type Book struct {
	vault, remote *vault
	password      *secret.SecretString
	gitCache      *gitCache
	mu            sync.Mutex
	dir           string
	settings      Settings
	notes         map[string]Note
	history       map[string]*timeline
	version       int64
	git, drive    *job
	unlock        func() error
	closed        bool
}

// The caller owns password. The book keeps a separate session buffer that
// is cleared on close. Automatic unlock never needs an immutable string.
func Open(dir string, password *secret.SecretString, setup bool) (*Book, error) {
	b := &Book{dir: dir, notes: make(map[string]Note), settings: Settings{Branch: "main"}, git: newJob(), drive: newJob()}
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		if err = json.Unmarshal(data, &b.settings); err != nil {
			return nil, fmt.Errorf("settings: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if b.settings.TrashDays < MinTrashDays {
		b.settings.TrashDays = DefaultTrashDays
	}
	b.password, err = password.Clone()
	if err != nil {
		return nil, err
	}
	if err := b.load(setup); err != nil {
		b.password.Destroy()
		return nil, err
	}
	// An unavailable file during cleanup must not prevent offline reading.
	// The periodic job retries and reports persistent failures.
	if err := b.pruneTrash(time.Now()); err != nil {
		b.git.set(err.Error())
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
	if s.TrashDays == 0 {
		s.TrashDays = DefaultTrashDays
	}
	if s.TrashDays < MinTrashDays {
		return errors.New("keep notes in Trash for at least one day")
	}
	if s.Drive != "" && !validDrive(s.Drive) {
		return errors.New("select a Google Drive backup destination")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errClosed
	}
	if old := b.settings; old.Fingerprint != "" {
		if old.Repository == s.Repository {
			if s.Fingerprint != "" && s.Fingerprint != old.Fingerprint {
				return errors.New("SSH host key mismatch")
			}
			s.Fingerprint = old.Fingerprint
		} else if old.Fingerprint == s.Fingerprint {
			s.Fingerprint = ""
		}
	}
	if err := validate(s); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(b.dir, "settings.json"), data); err != nil {
		return err
	}
	old, version := b.settings, b.version
	b.settings = s
	err = b.pruneTrash(time.Now())
	if !sameGit(old, s) || b.version != version {
		b.git.notify(true)
	}
	if old.Drive != s.Drive || b.version != version {
		b.drive.notify(true)
	}
	return err
}

func validDrive(target string) bool {
	kind, value, _ := strings.Cut(target, ":")
	switch kind {
	case "content":
		return strings.HasPrefix(value, "//") && len(value) > 2
	case "folder":
		return filepath.IsAbs(value)
	case "android-drive":
		return len(value) == 2*sha256.Size && strings.Trim(value, "0123456789abcdef") == ""
	case "google-oauth":
		return validID(value)
	case "google-drive":
		return strings.TrimSpace(value) != ""
	}
	return false
}

// Files contain one JSON mapping (valid YAML) as front matter, then the original Markdown.
func frontMatter(n Note) []byte {
	n.HasConflict, n.Revision = false, ""
	// Shadow the body field so the note text appears only below the header.
	data, _ := json.Marshal(struct {
		Note
		Text string `json:",omitempty"`
	}{Note: n})
	header := make([]byte, 0, len(data)+9)
	header = append(header, "---\n"...)
	header = append(header, data...)
	return append(header, "\n---\n"...)
}

func encode(n Note) []byte {
	return append(frontMatter(n), n.Text...)
}

// A peer can replace content without changing Updated.
// Compare the exact version loaded by the editor, including metadata, even
// when devices have independently encrypted the same note.
func revisionID(plain []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(plain))
}

func decode(file string, data []byte) (Note, error) {
	var n Note
	// Accept Windows front matter but keep the original body byte for byte.
	// Normalizing only on read made unchanged notes look edited on every sync.
	lines := bytes.SplitN(data, []byte("\n"), 4)
	if !utf8.Valid(data) || len(lines) != 4 || strings.TrimSuffix(string(lines[0]), "\r") != "---" ||
		strings.TrimSuffix(string(lines[2]), "\r") != "---" ||
		json.Unmarshal(lines[1], &n) != nil || !validID(n.ID) || file != n.ID+".md" ||
		(n.ConflictOf != "" && (!validID(n.ConflictOf) || n.ConflictOf == n.ID)) {
		return Note{}, fmt.Errorf("invalid Dense Notes file %q", file)
	}
	if n.Text != "" {
		return Note{}, fmt.Errorf("in %s, put the note body after the second --- line, outside the JSON header", file)
	}
	n.HasConflict = false
	n.Revision = revisionID(data)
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
	if b.closed {
		return errClosed
	}
	// The reader requires UTF-8. Never replace a readable note with a
	// malformed edit that would prevent the whole notebook reopening.
	if !utf8.ValidString(n.Text) {
		return errors.New("invalid note text, expected UTF-8")
	}
	n.HasConflict = false
	plain := encode(n)
	if err := atomicWrite(filepath.Join(b.Folder(), n.ID+".md"), b.vault.sealNote(n.ID, plain)); err != nil {
		return err
	}
	n.Revision = revisionID(plain)
	n.Tags = slices.Clone(n.Tags)
	b.notes[n.ID] = n
	b.version++
	return nil
}

func New(tags ...string) Note {
	return Note{ID: NewID(), Created: time.Now().UnixMilli(), Tags: tags}
}

func (n Note) Name() string {
	if strings.TrimSpace(n.Title) == "" {
		return "Untitled"
	}
	return n.Title
}

func conflict(n Note) Note {
	if n.ConflictOf == "" {
		n.ConflictOf = n.ID
	}
	n.ID = NewID()
	n.Trashed, n.TrashedAt = false, 0
	return n
}

func (b *Book) Save(n Note) (Note, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.save(n, false)
}

func (b *Book) save(n Note, restore bool) (Note, error) {
	if b.closed {
		return n, errClosed
	}
	if !validID(n.ID) {
		return n, errors.New("invalid note ID")
	}
	// A fetch may have completed between the last redraw and this keystroke.
	old := b.notes[n.ID]
	n.ConflictOf = old.ConflictOf
	if old.Updated != n.Updated || old.Revision != n.Revision {
		n = conflict(n)
	}
	if err := b.checkpoint(old, n, restore); err != nil {
		return n, err
	}
	now := time.Now().UnixMilli()
	n.Updated = max(n.Updated+1, now)
	switch {
	case !n.Trashed:
		n.TrashedAt = 0
	case old.Trashed && old.TrashedAt > 0:
		n.TrashedAt = old.TrashedAt
	default:
		n.TrashedAt = now
	}
	if err := b.write(n); err != nil {
		return n, err
	}
	b.git.notify(false)
	b.drive.notify(false)
	n.Revision = b.notes[n.ID].Revision
	if t := b.history[n.ID]; t != nil {
		t.head = n.Revision
	}
	n.HasConflict = b.hasConflict(n)
	return n, nil
}

func (b *Book) remove(id string) error {
	if !validID(id) {
		return errors.New("invalid note ID")
	}
	if err := b.removeHistory(id); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(b.Folder(), id+".md")); err != nil {
		return err
	}
	delete(b.notes, id)
	b.version++
	return nil
}

// pruneTrash runs with the notebook locked. The same durable removal path
// serves manual deletion and expiry. Git compares the result to its last
// shared snapshot, so offline deletions survive a restart.
func (b *Book) pruneTrash(now time.Time) error {
	for id, n := range b.notes {
		if !n.Trashed {
			continue
		}
		if n.TrashedAt <= 0 {
			// Earlier versions did not record when a note entered Trash.
			// Give those notes a full retention period from first discovery.
			n.TrashedAt = now.UnixMilli()
			if err := b.write(n); err != nil {
				return fmt.Errorf("date trashed note: %w", err)
			}
			continue
		}
		// Also protect edits made while a note was in Trash. Divide before
		// comparing to avoid overflowing a duration for a long retention.
		age := now.UnixMilli() - max(n.TrashedAt, n.Updated)
		if age/(24*time.Hour).Milliseconds() >= int64(b.settings.TrashDays) {
			if err := b.remove(id); err != nil {
				return fmt.Errorf("empty expired trash: %w", err)
			}
		}
	}
	return nil
}

func (b *Book) Delete(n Note) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errClosed
	}
	old := b.notes[n.ID]
	if !old.Trashed || old.Updated != n.Updated || old.Revision != n.Revision {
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
	snapshot := b.snapshot()
	groups := make(map[string]int)
	for _, n := range snapshot {
		groups[n.groupID()]++
	}
	for _, n := range snapshot {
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
			n.HasConflict = groups[n.groupID()] > 1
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
