package notebook

import (
	"errors"
	"maps"
	"slices"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
)

// Each entry references a regular encrypted note blob. This allows the tree
// to retain a previous Git snapshot without copying or re-encrypting it.
// The plain revision digest never becomes a Git path.
type versionIndex map[string][]versionRef

func sameHistory(a, b versionIndex) bool {
	return maps.EqualFunc(a, b, sameVersions)
}

func sameVersions(x, y []versionRef) bool {
	return slices.EqualFunc(x, y, func(l, r versionRef) bool { return l.revision == r.revision })
}

func gitVersion(repo storage.Storer, v *vault, id string, hash plumbing.Hash) (Note, error) {
	data, err := readBlob(repo, hash)
	if err != nil {
		return Note{}, err
	}
	return v.open(id+".md", data)
}

func (r *revision) readHistory(repo storage.Storer, tree plumbing.Hash, prev revision) error {
	dirs, err := object.GetTree(repo, tree)
	if err != nil {
		return err
	}
	r.history = make(versionIndex)
	r.historyTrees = make(map[string]plumbing.Hash)
	for _, dir := range dirs.Entries {
		id := dir.Name
		if dir.Mode != filemode.Dir || r.notes[id].ID == "" || r.history[id] != nil {
			return errors.New("unexpected Git history directory")
		}
		r.historyTrees[id] = dir.Hash
		if prev.vault == r.vault && prev.historyTrees[id] == dir.Hash && !dir.Hash.IsZero() {
			r.history[id] = prev.history[id]
			continue
		}
		files, err := object.GetTree(repo, dir.Hash)
		if err != nil {
			return err
		}
		if len(files.Entries) == 0 || len(files.Entries) > maxVersions {
			return errors.New("invalid Git version count")
		}
		known := map[string]versionRef{}
		if prev.vault == r.vault {
			for _, ref := range prev.history[id] {
				known[ref.name] = ref
			}
		}
		refs := make([]versionRef, 0, len(files.Entries))
		for _, e := range files.Entries {
			if e.Mode != filemode.Regular || e.Name != e.Hash.String() {
				return errors.New("unexpected Git history entry")
			}
			ref, ok := known[e.Name]
			if !ok {
				n, err := gitVersion(repo, r.vault, id, e.Hash)
				if err != nil {
					return err
				}
				ref = describe(n, e.Name)
			}
			refs = append(refs, ref)
		}
		slices.SortFunc(refs, orderVersions)
		for i := 1; i < len(refs); i++ {
			if refs[i-1].revision == refs[i].revision {
				return errors.New("duplicate Git version")
			}
		}
		if retained(refs) != len(refs) {
			return errors.New("oversized Git history")
		}
		r.history[id] = refs
	}
	return nil
}

// The two branches can have different checkpoints even when their live
// notes match. Merge by exact revision with the same ordering and retention
// on every peer. Ignore history for notes that were permanently deleted.
func (b *Book) mergeHistory(repo storage.Storer, remote revision) (versionIndex, error) {
	result := make(versionIndex)
	for id, live := range b.notes {
		t, err := b.timeline(id)
		if err != nil {
			return nil, err
		}
		source := id
		if live.ConflictOf != "" && remote.notes[id].ID == "" {
			// A concurrent edit moved to a new ID. Carry its branch's
			// history along so selecting that copy preserves its past.
			source = live.ConflictOf
		}
		if source == id && sameVersions(t.refs, remote.history[id]) && same(live, remote.notes[id]) {
			if len(t.refs) > 0 {
				result[id] = remote.history[id]
			}
			continue
		}
		for _, ref := range remote.history[source] {
			if _, ok := slices.BinarySearchFunc(t.refs, ref, orderVersions); ok {
				continue
			}
			n, err := gitVersion(repo, remote.vault, source, plumbing.NewHash(ref.name))
			if err != nil {
				return nil, err
			}
			n.ID = id
			if err := b.remember(n); err != nil {
				return nil, err
			}
		}
		// Keep the previous shared state even if the next sync interrupts
		// an editing burst. Conflict alternatives retain their own IDs.
		prev := remote.notes[id]
		if prev.ID != "" && !sameEdit(prev, live) && prev.ConflictOf == live.ConflictOf && !b.hasConflict(live) {
			if err := b.remember(prev); err != nil {
				return nil, err
			}
		}
		if len(t.refs) != 0 {
			result[id] = slices.Clone(t.refs)
		}
	}
	return result, nil
}

func (b *Book) historyTree(cache *gitCache, parent revision, history versionIndex) (plumbing.Hash, error) {
	v := parent.vault
	if v == nil {
		v = cache.local
	}
	var dirs []object.TreeEntry
	for id, refs := range history {
		if sameVersions(refs, parent.history[id]) {
			dirs = append(dirs, object.TreeEntry{Name: id, Mode: filemode.Dir, Hash: parent.historyTrees[id]})
			continue
		}
		entries := make([]object.TreeEntry, 0, len(refs))
		for _, ref := range refs {
			var hash plumbing.Hash
			switch i, found := slices.BinarySearchFunc(parent.history[id], ref, orderVersions); {
			case found:
				hash = plumbing.NewHash(parent.history[id][i].name)
			case parent.notes[id].Revision == ref.revision:
				hash = parent.blobs[id]
			default:
				// The local file is immutable. If it was pruned during
				// this push, fail and take a fresh snapshot on retry.
				dir, err := b.historyDir(id, false)
				if err != nil {
					return plumbing.ZeroHash, err
				}
				n, err := readVersion(cache.local, dir, id, ref.name)
				if err != nil {
					return plumbing.ZeroHash, err
				}
				hash, err = putBlob(cache.repo, v.seal(n))
				if err != nil {
					return plumbing.ZeroHash, err
				}
			}
			entries = append(entries, object.TreeEntry{Name: hash.String(), Mode: filemode.Regular, Hash: hash})
		}
		hash, err := putTree(cache.repo, entries)
		if err != nil {
			return plumbing.ZeroHash, err
		}
		dirs = append(dirs, object.TreeEntry{Name: id, Mode: filemode.Dir, Hash: hash})
	}
	if len(dirs) == 0 {
		return plumbing.ZeroHash, nil
	}
	return putTree(cache.repo, dirs)
}

func (h versionIndex) imagePaths(notes map[string]Note) []string {
	paths := imagePaths(slices.Collect(maps.Values(notes)))
	for _, refs := range h {
		for _, ref := range refs {
			paths = append(paths, ref.images...)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}
