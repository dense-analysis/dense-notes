package notebook

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dense.notes/packages/markdown"
)

// A session's undo stack belongs to its editor. Checkpoints survive a restart
// and are merged independently of the live note, never as competing edits.
const (
	maxVersions   = 50
	historyBudget = 8 << 20 // per note, always allow the most recent snapshot
)

// Keep a small immutable index. Reading a notebook or polling Git should
// not require keeping dozens of copies of every note's body in memory.
type versionRef struct {
	revision string
	updated  int64
	size     int
	images   []string
	name     string // local random name, or the encrypted Git blob ID
}

func describe(n Note, name string) versionRef {
	return versionRef{n.Revision, n.Updated, len(n.Text) + len(frontMatter(n)), markdown.Images(n.Text), name}
}

func orderVersions(a, b versionRef) int {
	return cmp.Or(cmp.Compare(b.updated, a.updated), strings.Compare(a.revision, b.revision))
}

func retained(refs []versionRef) int {
	used := 0
	for i, r := range refs {
		used += r.size
		if i == maxVersions || i > 0 && used > historyBudget {
			return i
		}
	}
	return len(refs)
}

type timeline struct {
	refs []versionRef
	last time.Time // first change in the current editing burst
	head string    // exact local save, invalidated by a peer edit
}

func (b *Book) historyDir(id string, create bool) (string, error) {
	if !validID(id) {
		return "", errors.New("invalid note ID")
	}
	path := b.dir
	for _, part := range []string{"history", id} {
		path = filepath.Join(path, part)
		if create {
			if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
		}
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", errors.New("invalid version history directory")
		}
	}
	return path, nil
}

func readVersion(v *vault, dir, id, name string) (Note, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return Note{}, err
	}
	if !info.Mode().IsRegular() {
		return Note{}, errors.New("invalid saved note version")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	plain, err := v.aead.Open(nil, nil, data, []byte("history:"+id+"/"+name))
	if err != nil {
		return Note{}, errors.New("cannot authenticate saved note version")
	}
	defer clear(plain)
	return decode(id+".md", plain)
}

// All index changes are protected by Book.mu. Partial writes have temporary
// names, so a crash can at most leave an extra copy of the current revision.
func (b *Book) timeline(id string) (*timeline, error) {
	if t := b.history[id]; t != nil {
		return t, nil
	}
	t := &timeline{}
	dir, err := b.historyDir(id, false)
	if err == nil {
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if strings.HasPrefix(f.Name(), ".save-") {
				continue
			}
			if !validID(f.Name()) || !f.Type().IsRegular() {
				return nil, errors.New("invalid saved note version")
			}
			n, err := readVersion(b.vault, dir, id, f.Name())
			if err != nil {
				return nil, err
			}
			t.refs = append(t.refs, describe(n, f.Name()))
		}
		slices.SortFunc(t.refs, orderVersions)
		if err := t.trim(dir); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if b.history == nil {
		b.history = make(map[string]*timeline)
	}
	b.history[id] = t
	return t, nil
}

func (t *timeline) trim(dir string) error {
	keep := retained(t.refs)
	for len(t.refs) > keep {
		i := len(t.refs) - 1
		if err := os.Remove(filepath.Join(dir, t.refs[i].name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		t.refs = t.refs[:i]
	}
	return nil
}

func (b *Book) remember(n Note) error {
	t, err := b.timeline(n.ID)
	if err != nil {
		return err
	}
	// Normalize to the exact bytes being archived, including for a copy
	// that inherited another ID or an edited front matter representation.
	plain := encode(n)
	defer clear(plain)
	n.Revision = revisionID(plain)
	ref := describe(n, NewID())
	index, found := slices.BinarySearchFunc(t.refs, ref, orderVersions)
	if found || index >= maxVersions {
		return nil
	}
	// A manually pasted link can point to an image that never existed
	// here. Don't let a broken intermediate draft prevent the corrected
	// note from syncing, or advertise a version that cannot be restored.
	for _, path := range ref.images {
		if _, err := os.Lstat(filepath.Join(b.Folder(), path)); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
	}
	dir, err := b.historyDir(n.ID, true)
	if err != nil {
		return err
	}
	data := b.vault.aead.Seal(nil, nil, plain, []byte("history:"+n.ID+"/"+ref.name))
	if err := atomicWrite(filepath.Join(dir, ref.name), data); err != nil {
		return err
	}
	t.refs = slices.Insert(t.refs, index, ref)
	return t.trim(dir)
}

func (b *Book) checkpoint(old, next Note, force bool) error {
	if old.ID == "" || sameEdit(old, next) {
		return nil
	}
	if old.ID != next.ID {
		// A stale editor draft became a conflict copy. Inherit the prior
		// checkpoints, never the other editor's unseen changes.
		t, err := b.timeline(old.ID)
		if err != nil {
			return err
		}
		for _, ref := range t.refs {
			if ref.updated > next.Updated {
				continue
			}
			n, err := b.loadVersion(old.ID, ref)
			if err != nil {
				return err
			}
			n.ID = next.ID
			if err := b.remember(n); err != nil {
				return err
			}
		}
		return nil
	}
	now := time.Now()
	// Continuous typing produces many local autosaves. Keep the start of
	// each burst, as well as explicit state changes and the pre-restore note.
	metadata := old.Pinned != next.Pinned || old.Archived != next.Archived || old.Trashed != next.Trashed ||
		!slices.Equal(old.Tags, next.Tags) || old.ConflictOf != next.ConflictOf
	if t := b.history[old.ID]; t != nil && t.head == old.Revision && !force && !metadata &&
		now.Sub(t.last) < time.Minute && now.UnixMilli()-old.Updated < 10_000 &&
		strings.Count(old.Text, "images/") <= strings.Count(next.Text, "images/") {
		return nil
	}
	if err := b.remember(old); err != nil {
		return fmt.Errorf("save version: %w", err)
	}
	if force || metadata {
		b.history[old.ID].last = time.Time{}
	} else {
		b.history[old.ID].last = now
	}
	return nil
}

// Versions returns the previous versions of this note, most recent first.
// Clients receive independent tag slices and never supply the restored body.
func (b *Book) Versions(id string) ([]Note, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errClosed
	}
	current, ok := b.notes[id]
	if !ok {
		return nil, errors.New("note no longer exists")
	}
	t, err := b.timeline(id)
	if err != nil {
		return nil, err
	}
	versions := make([]Note, 0, len(t.refs))
	for _, ref := range t.refs {
		if ref.revision == current.Revision {
			continue
		}
		n, err := b.loadVersion(id, ref)
		if err != nil {
			return nil, err
		}
		versions = append(versions, n)
	}
	return versions, nil
}

func (b *Book) loadVersion(id string, ref versionRef) (Note, error) {
	dir, err := b.historyDir(id, false)
	if err != nil {
		return Note{}, err
	}
	n, err := readVersion(b.vault, dir, id, ref.name)
	if err == nil && n.Revision != ref.revision {
		return Note{}, errors.New("saved note version changed")
	}
	return n, err
}

// RestoreVersion is a forward edit against the exact revision reviewed.
// A concurrent remote edit must be reviewed before it can be overwritten.
// Retain the live identity and conflict group, never revive a resolved link.
func (b *Book) RestoreVersion(current Note, revision string) (Note, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return Note{}, errClosed
	}
	live, ok := b.notes[current.ID]
	if !ok || live.Revision != current.Revision || live.Updated != current.Updated {
		return Note{}, errors.New("note changed, reopen version history")
	}
	t, err := b.timeline(live.ID)
	if err != nil {
		return Note{}, err
	}
	for _, ref := range t.refs {
		if ref.revision != revision || revision == live.Revision {
			continue
		}
		n, err := b.loadVersion(live.ID, ref)
		if err != nil {
			return Note{}, err
		}
		for _, path := range ref.images {
			data, err := b.readImage(path)
			if err != nil {
				return Note{}, err
			}
			if _, err = b.vault.openImage(path, data); err != nil {
				return Note{}, err
			}
		}
		n.Created, n.Updated, n.Revision = live.Created, live.Updated, live.Revision
		return b.save(n, true)
	}
	return Note{}, errors.New("version no longer available")
}

func (b *Book) removeHistory(id string) error {
	dir, err := b.historyDir(id, false)
	if err == nil {
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, file := range files {
			if !file.Type().IsRegular() || (!validID(file.Name()) && !strings.HasPrefix(file.Name(), ".save-")) {
				return errors.New("unexpected file in version history")
			}
		}
		for _, file := range files {
			if err := os.Remove(filepath.Join(dir, file.Name())); err != nil {
				return err
			}
		}
		if err := os.Remove(dir); err != nil {
			return err
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	delete(b.history, id)
	return nil
}
