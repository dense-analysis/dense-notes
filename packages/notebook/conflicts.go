package notebook

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

func (n Note) groupID() string {
	return cmp.Or(n.ConflictOf, n.ID)
}

func (b *Book) hasConflict(n Note) bool {
	for _, other := range b.notes {
		if other.ID != n.ID && other.groupID() == n.groupID() {
			return true
		}
	}
	return false
}

// Conflicts returns all versions, including ones outside the current view.
// The ID of the original note groups copies even after that note is gone.
func (b *Book) Conflicts(id string) []Note {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.conflicts(id)
}

func (b *Book) conflicts(id string) []Note {
	group := b.notes[id].groupID()
	var versions []Note
	for _, n := range b.notes {
		if n.groupID() == group {
			n.Tags = slices.Clone(n.Tags)
			n.HasConflict = true
			versions = append(versions, n)
		}
	}
	if len(versions) < 2 {
		return []Note{}
	}
	slices.SortFunc(versions, func(a, b Note) int {
		return cmp.Or(cmp.Compare(b.Updated, a.Updated), cmp.Compare(a.ID, b.ID))
	})
	return versions
}

// Resolve only acts on the exact versions the user reviewed. Never apply
// content supplied by a client or permanently delete an unselected version.
func (b *Book) Resolve(versions []Note, keep []string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errClosed
	}
	if len(versions) < 2 || len(keep) == 0 {
		return errors.New("choose at least one version to keep")
	}
	current := b.conflicts(versions[0].ID)
	if !slices.EqualFunc(current, versions, same) {
		return errors.New("versions changed, review the conflict again")
	}
	selected := make(map[string]bool, len(keep))
	for _, id := range keep {
		if !slices.ContainsFunc(current, func(n Note) bool { return n.ID == id }) {
			return errors.New("unknown conflict version")
		}
		selected[id] = true
	}
	// Save the selected versions first so a failed write cannot leave all
	// copies in Trash. Each file stays independently readable and recoverable.
	now := time.Now().UnixMilli()
	for _, retain := range []bool{true, false} {
		for _, n := range current {
			if selected[n.ID] != retain {
				continue
			}
			if err := b.remember(n); err != nil {
				return err
			}
			n.ConflictOf = ""
			n.Trashed = !retain
			n.TrashedAt = 0
			if n.Trashed {
				n.TrashedAt = now
			}
			n.Updated = max(n.Updated+1, now)
			if err := b.write(n); err != nil {
				return err
			}
		}
	}
	b.Run()
	return nil
}

// Devices can resolve the same comparison differently while offline.
// If their only disagreement is which versions to keep, compare the union
// of their choices once. Merging those as independent edits would duplicate
// each version, pairing it with its own trashed copy.
func competingSelections(base, local, remote map[string]Note) map[string]Note {
	groups := make(map[string][]string)
	for id, old := range base {
		if old.ConflictOf != "" {
			groups[old.ConflictOf] = append(groups[old.ConflictOf], id)
		}
	}
	result := make(map[string]Note)
groups:
	for group, ids := range groups {
		if original, ok := base[group]; ok && original.ConflictOf == "" {
			ids = append(ids, group)
		}
		var keep []string
		different := false
		for _, id := range ids {
			l, r := local[id], remote[id]
			// Resolve updates every stamp. An earlier merge may already
			// have relinked some choices, locally after an interrupted
			// sync or remotely after two other devices disagreed.
			if l.ID == "" || r.ID == "" || min(l.Updated, r.Updated) <= base[id].Updated {
				continue groups
			}
			for _, n := range []Note{l, r} {
				if link := n.ConflictOf; link != "" && (n.Trashed || base[link].groupID() != group) {
					continue groups
				}
			}
			different = different || l.Trashed != r.Trashed || l.ConflictOf != r.ConflictOf
			if !l.Trashed || !r.Trashed {
				keep = append(keep, id)
			}
			l.Trashed, l.ConflictOf = r.Trashed, r.ConflictOf
			if !sameEdit(l, r) {
				continue groups
			}
		}
		if !different || len(keep) < 2 {
			continue
		}
		// Never relink a version both devices discarded.
		root := group
		if !slices.Contains(keep, root) {
			root = slices.Min(keep)
		}
		for _, id := range keep {
			n := local[id]
			n.Trashed, n.TrashedAt, n.ConflictOf = false, 0, ""
			if id != root {
				n.ConflictOf = root
			}
			if sameEdit(n, remote[id]) {
				n = remote[id]
			} else if !sameEdit(n, local[id]) {
				n.Updated = max(n.Updated, remote[id].Updated) + 1
			}
			result[id] = n
		}
	}
	return result
}
