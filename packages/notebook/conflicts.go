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
