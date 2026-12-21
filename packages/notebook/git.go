package notebook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage"
)

var address = regexp.MustCompile(`^(ssh://([\w.-]+@)?[\w.-]+(:[0-9]+)?/|[\w.-]+@[\w.-]+:)/?[\w.~/+-]+$`)

func validate(s Settings) error {
	if s.Repository == "" {
		return nil
	}
	if !address.MatchString(s.Repository) {
		return errors.New("use an SSH repository such as git@host:owner/notes.git")
	}
	ep, err := transport.NewEndpoint(s.Repository)
	if err != nil || ep.Protocol != "ssh" || ep.Host == "" || ep.Password != "" {
		return errors.New("invalid SSH repository")
	}
	if s.KeyPath == "" {
		return errors.New("select the SSH private key")
	}
	if err := plumbing.NewBranchReferenceName(s.Branch).Validate(); err != nil || strings.HasPrefix(s.Branch, "-") {
		return errors.New("invalid branch name")
	}
	if s.Fingerprint != "" && !strings.HasPrefix(s.Fingerprint, "SHA256:") {
		return errors.New("invalid saved SSH host key")
	}
	return nil
}

const (
	incoming plumbing.ReferenceName = "refs/dense/incoming"
	outgoing plumbing.ReferenceName = "refs/dense/outgoing"
)

type revision struct {
	hash         plumbing.Hash
	root         []object.TreeEntry
	notes        map[string]Note
	blobs        map[string]plumbing.Hash
	images       map[string]gitImage
	history      versionIndex
	historyTrees map[string]plumbing.Hash
	vault        *vault // nil only before the first encrypted commit
}

func readBlob(repo storage.Storer, hash plumbing.Hash) ([]byte, error) {
	blob, err := object.GetBlob(repo, hash)
	if err != nil {
		return nil, err
	}
	reader, err := blob.Reader()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// Never check out untrusted paths, links, hooks or filters. Retain other top-level files by hash.
func (b *Book) readRevision(repo storage.Storer, hash plumbing.Hash, prev revision) (revision, error) {
	if hash == prev.hash {
		return prev, nil
	}
	rev := revision{hash: hash, notes: map[string]Note{}, blobs: map[string]plumbing.Hash{}}
	if hash.IsZero() {
		return rev, nil
	}
	commit, err := object.GetCommit(repo, hash)
	if err != nil {
		return rev, err
	}
	tree, err := commit.Tree()
	if err != nil {
		return rev, err
	}
	var files *object.Tree
	for _, entry := range tree.Entries {
		if entry.Name != "notes" {
			rev.root = append(rev.root, entry)
			continue
		}
		if entry.Mode != filemode.Dir || files != nil {
			return rev, errors.New("expected a single notes directory")
		}
		files, err = object.GetTree(repo, entry.Hash)
		if err != nil {
			return rev, err
		}
	}
	if files == nil {
		files = &object.Tree{}
	}
	var history plumbing.Hash
	// Find and authenticate the header before interpreting any note.
	for _, e := range files.Entries {
		if e.Name == "history" && e.Mode == filemode.Dir && history.IsZero() {
			history = e.Hash
			continue
		}
		if e.Name == "images" && e.Mode == filemode.Dir && rev.images == nil {
			rev.images, err = readImageTree(repo, e.Hash)
			if err != nil {
				return rev, err
			}
			continue
		}
		if e.Mode != filemode.Regular || e.Name != vaultFile && !strings.HasSuffix(e.Name, ".md") {
			return rev, fmt.Errorf("unexpected entry in notes: %s", e.Name)
		}
		if e.Name == vaultFile {
			if rev.vault != nil {
				return rev, errors.New("duplicate Git vault header")
			}
			data, err := readBlob(repo, e.Hash)
			if err != nil {
				return rev, err
			}
			if prev.vault != nil && !bytes.Equal(prev.vault.header, data) {
				return rev, errors.New("Git vault header changed, local notes kept")
			}
			rev.vault, err = b.remoteVault(data)
			if err != nil {
				return rev, err
			}
		}
	}
	if rev.vault == nil {
		if prev.vault != nil || len(files.Entries) != 0 {
			return rev, errors.New("missing Git vault header, local notes kept")
		}
		return rev, nil // An empty branch or unrelated top-level files.
	}
	for _, e := range files.Entries {
		if e.Name == vaultFile || e.Name == "images" || e.Name == "history" {
			continue
		}
		id := strings.TrimSuffix(e.Name, ".md")
		if _, exists := rev.notes[id]; exists {
			return rev, errors.New("duplicate Git note")
		}
		// The same blob under the same name and vault was already checked.
		n, exists := prev.notes[id]
		if !exists || prev.vault != rev.vault || prev.blobs[id] != e.Hash {
			data, err := readBlob(repo, e.Hash)
			if err != nil {
				return rev, err
			}
			n, err = rev.vault.open(e.Name, data)
			if err != nil {
				return rev, err
			}
		}
		rev.notes[id] = n
		rev.blobs[id] = e.Hash
	}
	if !history.IsZero() {
		if err := rev.readHistory(repo, history, prev); err != nil {
			return rev, err
		}
	}
	return rev, rev.checkImages()
}

func putObject(repo storage.Storer, value interface {
	Encode(plumbing.EncodedObject) error
}) (plumbing.Hash, error) {
	obj := repo.NewEncodedObject()
	if err := value.Encode(obj); err != nil {
		return plumbing.ZeroHash, err
	}
	return repo.SetEncodedObject(obj)
}

func putTree(repo storage.Storer, entries []object.TreeEntry) (plumbing.Hash, error) {
	sort.Sort(object.TreeEntrySorter(entries))
	return putObject(repo, &object.Tree{Entries: entries})
}

func putBlob(repo storage.Storer, data []byte) (plumbing.Hash, error) {
	obj := &plumbing.MemoryObject{}
	obj.SetType(plumbing.BlobObject)
	obj.SetSize(int64(len(data)))
	if _, err := obj.Write(data); err != nil {
		return plumbing.ZeroHash, err
	}
	return repo.SetEncodedObject(obj)
}

func (c *gitCache) commitNotes(parent revision, notes map[string]Note, images, history plumbing.Hash) (plumbing.Hash, error) {
	// The first writer establishes the branch salt. Subsequent devices
	// encrypt with that same branch vault, regardless of their local salts.
	v := parent.vault
	if v == nil {
		v = c.local
	}
	header, err := putBlob(c.repo, v.header)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	entries := []object.TreeEntry{{Name: vaultFile, Mode: filemode.Regular, Hash: header}}
	if !history.IsZero() {
		entries = append(entries, object.TreeEntry{Name: "history", Mode: filemode.Dir, Hash: history})
	}
	if !images.IsZero() {
		entries = append(entries, object.TreeEntry{Name: "images", Mode: filemode.Dir, Hash: images})
	}
	for id, n := range notes {
		// Reuse the exact randomized ciphertext for unchanged notes.
		hash := parent.blobs[id]
		if !same(parent.notes[id], n) {
			hash, err = putBlob(c.repo, v.seal(n))
			if err != nil {
				return plumbing.ZeroHash, err
			}
		}
		entries = append(entries, object.TreeEntry{Name: id + ".md", Mode: filemode.Regular, Hash: hash})
	}
	hash, err := putTree(c.repo, entries)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	root := append(parent.root, object.TreeEntry{Name: "notes", Mode: filemode.Dir, Hash: hash})
	tree, err := putTree(c.repo, root)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	who := object.Signature{Name: "Dense Notes", Email: "notes@localhost", When: time.Now()}
	commit := object.Commit{Author: who, Committer: who, Message: "Update notes\n", TreeHash: tree}
	if !parent.hash.IsZero() {
		commit.ParentHashes = []plumbing.Hash{parent.hash}
	}
	return putObject(c.repo, &commit)
}

func same(a, b Note) bool {
	// Revision identifies stale editor drafts, not synchronized content.
	a.Revision, b.Revision = "", ""
	return reflect.DeepEqual(a, b)
}

// Stamping legacy Trash independently on two devices isn't a user edit.
// Prefer a shared timestamp over a local migration of the same note.
func unchanged(a, b Note) bool {
	// A device updating its untouched guide has made no user edit.
	// Keep strict equality for Git blobs and backup file verification.
	if isPreviousWelcome(a) {
		a = initialWelcome()
	}
	if isPreviousWelcome(b) {
		b = initialWelcome()
	}
	a.TrashedAt = b.TrashedAt
	return same(a, b)
}

// Devices can make the same edit independently at different times.
func sameEdit(a, b Note) bool {
	// Independent imports of an undated note can also assign different
	// creation times. Its immutable ID still identifies the same note.
	a.Created, a.Updated = b.Created, b.Updated
	return unchanged(a, b)
}

// A failed write can interrupt a merge between recording a conflict
// and advancing the baseline. Don't make a second copy when retrying.
func (b *Book) hasConflictCopy(copy Note) bool {
	for id, existing := range b.notes {
		if existing.ConflictOf == copy.ConflictOf {
			copy.ID = id
			if unchanged(copy, existing) {
				return true
			}
		}
	}
	return false
}

// A peer resolving a collision keeps its own edit under the original ID
// and moves the other edit to a fresh ID. Match that copy before comparing
// the originals so a third writer doesn't create a duplicate. Only inspect
// new copies of the same note, never independent notes with similar text.
func (b *Book) matchConflictCopies(base, remote, review map[string]Note) error {
	for id, moved := range remote {
		root := moved.ConflictOf
		if root == "" || base[id].ID != "" {
			continue
		}
		l, r, old := b.notes[root], remote[root], base[root]
		if selected, ok := review[root]; ok && !same(selected, r) {
			continue
		}
		if old.ID == "" || l.ID == "" || r.ID == "" ||
			old.ConflictOf != "" || l.ConflictOf != "" || r.ConflictOf != "" ||
			unchanged(l, old) || unchanged(r, old) || sameEdit(l, r) {
			continue
		}
		original := moved
		original.ID, original.ConflictOf = root, ""
		existing := b.notes[id]
		switch {
		case sameEdit(original, l) && (existing.ID == "" || same(existing, moved)):
			// Both writers made the same edit. Durably save it under
			// the shared ID before accepting the peer's original.
			if existing.ID == "" {
				if err := b.write(moved); err != nil {
					return err
				}
			}
			review[root] = r
		case same(original, old) && existing.ID == "":
			// This is our exact last upload. Our newer local edit
			// supersedes it. Leave this ID absent during the merge.
			review[id] = Note{}
		}
	}
	return nil
}

// Merge by immutable ID, never by clock. An edit wins over deletion. If both sides
// changed the same note, preserve the local edit and save the other one separately.
func (b *Book) merge(base, remote map[string]Note) error {
	review := competingSelections(base, b.notes, remote)
	if err := b.matchConflictCopies(base, remote, review); err != nil {
		return err
	}
	for id, r := range remote {
		if selected, ok := review[id]; ok {
			if selected.ID != "" && !same(b.notes[id], selected) {
				if err := b.write(selected); err != nil {
					return err
				}
			}
			continue
		}
		l, old := b.notes[id], base[id]
		if isPreviousWelcome(r) && same(l, initialWelcome()) {
			continue
		}
		if same(l, r) || same(r, old) || (unchanged(r, old) && !unchanged(l, old)) {
			continue
		}
		if old.Trashed && r.Trashed && !unchanged(r, old) && r.Updated <= old.Updated {
			// A direct edit in Git may leave the original metadata intact.
			// An expiry on this device must not discard that incoming edit.
			r.TrashedAt = time.Now().UnixMilli()
		}
		if l.ID != "" && !unchanged(l, old) && !sameEdit(l, r) {
			// A peer may have picked this copy while we were editing
			// it offline. Start a new comparison for that note. Reusing
			// the old group would also pull back the discarded versions.
			if old.ConflictOf != "" && r.ConflictOf == "" && l.ConflictOf == old.ConflictOf {
				l.ConflictOf = ""
				if err := b.write(l); err != nil {
					return err
				}
			}
			// Unlike a new editor draft, the incoming version retains
			// its Trash status and retention date in either sync order.
			r.ID, r.ConflictOf = NewID(), l.groupID()
			if b.hasConflictCopy(r) {
				continue
			}
		}
		if err := b.write(r); err != nil {
			return err
		}
	}
	for id, old := range base {
		if _, ok := remote[id]; !ok && unchanged(b.notes[id], old) {
			if err := b.remove(id); err != nil {
				return err
			}
		}
	}
	return nil
}

func sameGit(a, b Settings) bool {
	a.Drive, a.TrashDays = b.Drive, b.TrashDays
	return a == b
}

func (b *Book) integrate(s Settings, cache *gitCache, stored plumbing.Hash, base, remote revision) (map[string]Note, versionIndex, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || !sameGit(b.settings, s) {
		return nil, nil, errors.New("settings changed")
	}
	version := b.version
	if base.hash != remote.hash {
		base.notes = b.firstSyncBase(base, remote)
		if err := b.merge(base.notes, remote.notes); err != nil {
			return nil, nil, err
		}
	}
	if err := b.pruneTrash(time.Now()); err != nil {
		return nil, nil, err
	}
	history, err := b.mergeHistory(cache.repo, remote)
	if err != nil {
		return nil, nil, err
	}
	if version != b.version {
		b.drive.notify(false)
	}
	// Edits made while pushing will differ from the snapshot and go into the next commit.
	if remote.hash != stored {
		if err := cache.recordBase(remote.hash); err != nil {
			return nil, nil, err
		}
	}
	cache.shared = remote
	return maps.Clone(b.notes), history, nil
}

func (b *Book) syncGit(ctx context.Context, s Settings) error {
	if err := validate(s); err != nil {
		return err
	}
	key, err := auth(b.dir, s)
	if err != nil {
		return err
	}
	return b.syncRepository(ctx, s, key, githubLFS(s, key))
}

func (b *Book) syncRepository(ctx context.Context, s Settings, key identity, lfs imageLFS) error {
	defer releaseLFS(lfs)
	cache, err := b.cacheFor(s)
	if err != nil {
		return err
	}
	repo := cache.repo
	remote := git.NewRemote(repo, &config.RemoteConfig{Name: "origin", URLs: []string{s.Repository}})
	branch := plumbing.NewBranchReferenceName(s.Branch)
	baseHash, err := readBase(cache.path)
	if err != nil {
		return err
	}
	err = remote.FetchContext(ctx, &git.FetchOptions{
		Auth: key, Tags: git.NoTags,
		RefSpecs: []config.RefSpec{config.RefSpec("+" + branch.String() + ":" + incoming.String())},
	})
	var tipHash plumbing.Hash
	switch {
	case errors.Is(err, transport.ErrEmptyRemoteRepository), errors.Is(err, git.NoMatchingRefSpecError{}):
		if !baseHash.IsZero() {
			return errors.New("remote branch disappeared, local notes kept")
		}
	case err == nil, errors.Is(err, git.NoErrAlreadyUpToDate):
		ref, err := repo.Reference(incoming)
		if err != nil {
			return err
		}
		tipHash = ref.Hash()
		if tipHash.IsZero() {
			return errors.New("missing fetched commit")
		}
	default:
		return err
	}
	// A missing or unrelated baseline cannot authorize any deletion.
	if !baseHash.IsZero() && baseHash != tipHash {
		rewritten := errors.New("Git history was rewritten, local notes kept. Restore the branch or choose a new branch")
		prev, err := object.GetCommit(repo, baseHash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			return rewritten
		}
		if err != nil {
			return err
		}
		next, err := object.GetCommit(repo, tipHash)
		if err != nil {
			return err
		}
		forward, err := prev.IsAncestor(next)
		if err != nil {
			return err
		}
		if !forward {
			return rewritten
		}
	}
	base, err := b.readRevision(repo, baseHash, cache.shared)
	if err != nil {
		return err
	}
	confirmed, err := cache.confirmedPush(baseHash, tipHash)
	if err != nil {
		return err
	}
	if confirmed != baseHash {
		base, err = b.readRevision(repo, confirmed, base)
		if err != nil {
			return err
		}
	}
	tip, err := b.readRevision(repo, tipHash, base)
	if err != nil {
		return err
	}
	if err := b.receiveImages(ctx, cache, base, tip, lfs); err != nil {
		return err
	}
	notes, history, err := b.integrate(s, cache, baseHash, base, tip)
	if err != nil {
		return err
	}
	clear(cache.received)
	if tip.vault != nil && maps.EqualFunc(notes, tip.notes, same) && sameHistory(history, tip.history) {
		clear(cache.uploaded)
		return nil
	}
	var images plumbing.Hash
	if paths := history.imagePaths(notes); len(paths) != 0 {
		images, err = b.imageTree(ctx, cache, tip, paths, lfs)
		if err != nil {
			return err
		}
	}
	versions, err := b.historyTree(cache, tip, history)
	if err != nil {
		return err
	}
	commit, err := cache.commitNotes(tip, notes, images, versions)
	if err != nil {
		return err
	}
	if err = repo.SetReference(plumbing.NewHashReference(outgoing, commit)); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b.mu.Lock()
	if b.closed || !sameGit(b.settings, s) {
		b.mu.Unlock()
		return errors.New("settings changed")
	}
	// Sync only the commit ID to disk before sending the push. Retain it
	// until a durable baseline establishes the outcome of the attempt.
	err = atomicWrite(cache.pendingPath(), []byte(commit.String()))
	b.mu.Unlock()
	if err != nil {
		return err
	}
	err = remote.PushContext(ctx, &git.PushOptions{
		Auth: key, RefSpecs: []config.RefSpec{config.RefSpec(outgoing.String() + ":" + branch.String())},
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errClosed
	}
	if err := cache.recordBase(commit); err != nil {
		return err
	}
	clear(cache.uploaded)
	return nil
}
