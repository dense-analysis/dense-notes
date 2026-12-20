package notebook

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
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
	baseline plumbing.ReferenceName = "refs/dense/base"
	outgoing plumbing.ReferenceName = "refs/dense/outgoing"
)

type revision struct {
	hash  plumbing.Hash
	root  []object.TreeEntry
	notes map[string]Note
}

// Never check out untrusted paths, links, hooks or filters. Retain other top-level files by hash.
func readRevision(repo *git.Repository, ref plumbing.ReferenceName) (revision, error) {
	rev := revision{notes: map[string]Note{}}
	r, err := repo.Reference(ref, true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return rev, nil
	}
	if err != nil {
		return rev, err
	}
	rev.hash = r.Hash()
	commit, err := repo.CommitObject(rev.hash)
	if err != nil {
		return rev, err
	}
	tree, err := commit.Tree()
	if err != nil {
		return rev, err
	}
	for _, entry := range tree.Entries {
		if entry.Name != "notes" {
			rev.root = append(rev.root, entry)
			continue
		}
		if entry.Mode != filemode.Dir {
			return rev, errors.New("expected a notes directory")
		}
		files, err := repo.TreeObject(entry.Hash)
		if err != nil {
			return rev, err
		}
		for _, e := range files.Entries {
			if e.Mode != filemode.Regular || !strings.HasSuffix(e.Name, ".md") {
				return rev, fmt.Errorf("unexpected entry in notes: %s", e.Name)
			}
			blob, err := repo.BlobObject(e.Hash)
			if err != nil {
				return rev, err
			}
			reader, err := blob.Reader()
			if err != nil {
				return rev, err
			}
			data, err := io.ReadAll(reader)
			reader.Close()
			if err != nil {
				return rev, err
			}
			n, err := decode(e.Name, data)
			if err != nil {
				return rev, err
			}
			rev.notes[n.ID] = n
		}
	}
	return rev, nil
}

func putObject(repo *git.Repository, value interface {
	Encode(plumbing.EncodedObject) error
}) (plumbing.Hash, error) {
	obj := repo.Storer.NewEncodedObject()
	if err := value.Encode(obj); err != nil {
		return plumbing.ZeroHash, err
	}
	return repo.Storer.SetEncodedObject(obj)
}

func putTree(repo *git.Repository, entries []object.TreeEntry) (plumbing.Hash, error) {
	sort.Sort(object.TreeEntrySorter(entries))
	return putObject(repo, &object.Tree{Entries: entries})
}

func commitNotes(repo *git.Repository, parent revision, notes map[string]Note) (plumbing.Hash, error) {
	var entries []object.TreeEntry
	for id, n := range notes {
		data := encode(n)
		obj := &plumbing.MemoryObject{}
		obj.SetType(plumbing.BlobObject)
		obj.SetSize(int64(len(data)))
		if _, err := obj.Write(data); err != nil {
			return plumbing.ZeroHash, err
		}
		hash, err := repo.Storer.SetEncodedObject(obj)
		if err != nil {
			return plumbing.ZeroHash, err
		}
		entries = append(entries, object.TreeEntry{Name: id + ".md", Mode: filemode.Regular, Hash: hash})
	}
	root := parent.root
	if len(entries) > 0 {
		hash, err := putTree(repo, entries)
		if err != nil {
			return plumbing.ZeroHash, err
		}
		root = append(root, object.TreeEntry{Name: "notes", Mode: filemode.Dir, Hash: hash})
	}
	tree, err := putTree(repo, root)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	who := object.Signature{Name: "Dense Notes", Email: "notes@localhost", When: time.Now()}
	commit := object.Commit{Author: who, Committer: who, Message: "Update notes\n", TreeHash: tree}
	if !parent.hash.IsZero() {
		commit.ParentHashes = []plumbing.Hash{parent.hash}
	}
	return putObject(repo, &commit)
}

func same(a, b Note) bool { return reflect.DeepEqual(a, b) }

// Stamping legacy Trash independently on two devices isn't a user edit.
// Prefer a shared timestamp over a local migration of the same note.
func unchanged(a, b Note) bool {
	a.TrashedAt = b.TrashedAt
	return same(a, b)
}

// Merge by immutable ID, never by clock. An edit wins over deletion. If both sides
// changed the same note, preserve the local edit and save the other one separately.
func (b *Book) merge(base, remote map[string]Note) error {
	for id, r := range remote {
		l, old := b.notes[id], base[id]
		if same(l, r) || same(r, old) || (unchanged(r, old) && !unchanged(l, old)) {
			continue
		}
		if l.ID != "" && !unchanged(l, old) && !unchanged(l, r) {
			r = conflict(r)
		} else if old.Trashed && r.Trashed && !unchanged(r, old) && r.Updated <= old.Updated {
			// A direct edit in Git may leave the original metadata intact.
			// An expiry on this device must not discard that incoming edit.
			r.TrashedAt = time.Now().UnixMilli()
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
	a.Drive, b.Drive = "", ""
	return a == b
}

func (b *Book) integrate(s Settings, repo *git.Repository, base, remote revision) (map[string]Note, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || !sameGit(b.settings, s) {
		return nil, errors.New("settings changed")
	}
	version := b.version
	if err := b.merge(base.notes, remote.notes); err != nil {
		return nil, err
	}
	if err := b.pruneTrash(time.Now()); err != nil {
		return nil, err
	}
	if version != b.version {
		b.drive.notify(false)
	}
	// Edits made while pushing will differ from the snapshot and go into the next commit.
	if !remote.hash.IsZero() {
		if err := repo.Storer.SetReference(plumbing.NewHashReference(baseline, remote.hash)); err != nil {
			return nil, err
		}
	}
	return maps.Clone(b.notes), nil
}

func (b *Book) syncGit(ctx context.Context, s Settings) error {
	if err := validate(s); err != nil {
		return err
	}
	key, err := auth(b.dir, s)
	if err != nil {
		return err
	}
	path := filepath.Join(b.dir, "git", fmt.Sprintf("%x", sha256.Sum256([]byte(s.Repository+"\n"+s.Branch))))
	repo, err := git.PlainOpen(path)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		repo, err = git.PlainInit(path, true)
	}
	if err != nil {
		return err
	}
	remote := git.NewRemote(repo.Storer, &config.RemoteConfig{Name: "origin", URLs: []string{s.Repository}})
	branch := plumbing.NewBranchReferenceName(s.Branch)
	base, err := readRevision(repo, baseline)
	if err != nil {
		return err
	}
	err = remote.FetchContext(ctx, &git.FetchOptions{
		Auth: key, Tags: git.NoTags,
		RefSpecs: []config.RefSpec{config.RefSpec("+" + branch.String() + ":" + incoming.String())},
	})
	tip := revision{notes: map[string]Note{}}
	switch {
	case errors.Is(err, transport.ErrEmptyRemoteRepository), errors.Is(err, git.NoMatchingRefSpecError{}):
		if !base.hash.IsZero() {
			return errors.New("remote branch disappeared, local notes kept")
		}
	case err == nil, errors.Is(err, git.NoErrAlreadyUpToDate):
		tip, err = readRevision(repo, incoming)
		if err != nil {
			return err
		}
		if tip.hash.IsZero() {
			return errors.New("missing fetched commit")
		}
	default:
		return err
	}
	// Only a descendant of the last common commit can authorize a deletion.
	// A reset, force push or replaced repository must never erase local notes.
	if !base.hash.IsZero() && base.hash != tip.hash {
		prev, err := repo.CommitObject(base.hash)
		if err != nil {
			return err
		}
		next, err := repo.CommitObject(tip.hash)
		if err != nil {
			return err
		}
		forward, err := prev.IsAncestor(next)
		if err != nil {
			return err
		}
		if !forward {
			return errors.New("Git history was rewritten, local notes kept. Restore the branch or choose a new branch")
		}
	}
	notes, err := b.integrate(s, repo, base, tip)
	if err != nil {
		return err
	}
	if maps.EqualFunc(notes, tip.notes, same) {
		return nil
	}
	commit, err := commitNotes(repo, tip, notes)
	if err != nil {
		return err
	}
	if err = repo.Storer.SetReference(plumbing.NewHashReference(outgoing, commit)); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !sameGit(b.Settings(), s) {
		return errors.New("settings changed")
	}
	err = remote.PushContext(ctx, &git.PushOptions{
		Auth: key, RefSpecs: []config.RefSpec{config.RefSpec(outgoing.String() + ":" + branch.String())},
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return err
	}
	return repo.Storer.SetReference(plumbing.NewHashReference(baseline, commit))
}
