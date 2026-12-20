package notebook

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
)

// The Git worker owns the cache and its most recent authenticated snapshot.
type gitCache struct {
	path   string
	repo   storage.Storer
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
	head, err := object.GetCommit(c.repo, tip)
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
