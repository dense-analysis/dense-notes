package notebook

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// The Git worker owns the cache and its most recent authenticated snapshot.
type gitCache struct {
	path   string
	repo   *git.Repository
	local  *vault
	shared revision
	// A timeout or competing push can interrupt a batch. Remember only
	// completed transfers for this branch and encryption header.
	imageVault         *vault
	received, uploaded map[string]gitImage
}

func gitPath(dir string, s Settings) string {
	id := sha256.Sum256([]byte(s.Repository + "\n" + s.Branch))
	return filepath.Join(dir, "git", fmt.Sprintf("%x", id))
}

func (b *Book) cacheFor(s Settings) (*gitCache, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || !sameGit(s, b.settings) {
		return nil, errors.New("settings changed")
	}
	prefix := gitPath(b.dir, s)
	path := prefix + ".base"
	if b.gitCache == nil || b.gitCache.path != path {
		repo, err := openGitObjects(prefix, b.vault)
		if err != nil {
			return nil, err
		}
		b.gitCache = &gitCache{path: path, repo: repo, local: b.vault}
	}
	return b.gitCache, nil
}

func readBase(path string) (plumbing.Hash, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return plumbing.ZeroHash, nil
	}
	if err != nil {
		return plumbing.ZeroHash, err
	}
	hash := plumbing.NewHash(string(data))
	if hash.IsZero() || hash.String() != string(data) {
		return plumbing.ZeroHash, errors.New("invalid local Git baseline")
	}
	return hash, nil
}

func (c *gitCache) pendingPath() string {
	return strings.TrimSuffix(c.path, ".base") + ".pending"
}

// A push can complete on the server moments before a crash or disconnect.
// Only accept our exact outgoing commit as shared if it follows the saved
// baseline directly and the fetched branch includes it. A rejected push,
// another branch or an old marker must never advance the baseline.
func (c *gitCache) confirmedPush(base, tip plumbing.Hash) (plumbing.Hash, error) {
	if tip == base {
		return base, nil
	}
	pending, err := readBase(c.pendingPath())
	if err != nil || pending.IsZero() || pending == base {
		return base, err
	}
	head, err := c.repo.CommitObject(tip)
	if err != nil {
		return base, err
	}
	history := object.NewCommitPreorderIter(head, nil, []plumbing.Hash{base})
	defer history.Close()
	for {
		commit, err := history.Next()
		if errors.Is(err, io.EOF) {
			return base, nil
		}
		if err != nil {
			return base, err
		}
		if commit.Hash != pending {
			continue
		}
		if (base.IsZero() && commit.NumParents() == 0) ||
			(commit.NumParents() == 1 && commit.ParentHashes[0] == base) {
			return pending, nil
		}
		return base, nil
	}
}

func (c *gitCache) recordBase(hash plumbing.Hash) error {
	if err := atomicWrite(c.path, []byte(hash.String())); err != nil {
		return err
	}
	if err := os.Remove(c.pendingPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

var cacheName = regexp.MustCompile("^[0-9a-f]{64}$")

// Before discarding old local objects, retain each baseline so offline
// deletions still reconcile. Removing only objects leaves the old refs
// intact, so an interrupted migration can safely run again.
func migrateGitCaches(dir string) error {
	folder := filepath.Join(dir, "git")
	info, err := os.Lstat(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected a local Git cache directory")
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, file := range files {
		if !cacheName.MatchString(file.Name()) {
			continue
		}
		if !file.IsDir() {
			return errors.New("unexpected local Git cache entry")
		}
		if err := migrateGitCache(filepath.Join(folder, file.Name())); err != nil {
			return fmt.Errorf("migrate Git cache %s: %w", file.Name(), err)
		}
	}
	return nil
}

func migrateGitCache(path string) error {
	objects := filepath.Join(path, "objects")
	info, err := os.Lstat(objects)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected a Git objects directory")
	}
	repo, err := git.PlainOpen(path)
	if err != nil {
		return err
	}
	cfg, err := repo.Config()
	if err != nil {
		return err
	}
	if !cfg.Core.IsBare || len(cfg.Remotes) != 0 {
		return errors.New("unexpected Git repository in cache")
	}
	refs, err := repo.References()
	if err != nil {
		return err
	}
	var base plumbing.Hash
	if err := refs.ForEach(func(r *plumbing.Reference) error {
		switch r.Name() {
		case plumbing.HEAD, incoming, outgoing:
		case baseline:
			if r.Hash().IsZero() {
				return errors.New("invalid Git cache baseline")
			}
			base = r.Hash()
		default:
			return errors.New("unexpected Git reference in cache")
		}
		return nil
	}); err != nil {
		return err
	}
	if !base.IsZero() {
		if err := atomicWrite(path+".base", []byte(base.String())); err != nil {
			return err
		}
	}
	return os.RemoveAll(objects)
}
