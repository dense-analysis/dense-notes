package notebook

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/storage"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Fetched packs may contain private data, even on branches with
// an encrypted tip. Expose only the standard Storer interface (no raw
// pack writer) so go-git always passes individual objects through Seal.
// Config, the index and transient refs stay in memory.
type gitObjects struct {
	storage.Storer
	dir string
	v   *vault
}

func openGitObjects(path string, v *vault) (storage.Storer, error) {
	store := &gitObjects{Storer: memory.NewStorage(), dir: path + ".cache", v: v}
	if err := os.MkdirAll(store.dir, 0700); err != nil {
		return nil, err
	}
	// Initialize bare refs and config as usual. Retain only the encrypted
	// store, so reflection need not keep the Repository and Worktree APIs.
	if _, err := git.Init(store, nil); err != nil {
		return nil, err
	}
	base, err := readBase(path + ".base")
	if err != nil {
		return nil, err
	}
	// A cache removal requires one full fetch. Otherwise
	// advertise the last shared commit to request only newer objects.
	if !base.IsZero() {
		if err := store.HasEncodedObject(base); err == nil {
			err = store.SetReference(plumbing.NewHashReference(incoming, base))
			if err != nil {
				return nil, err
			}
		} else if !errors.Is(err, plumbing.ErrObjectNotFound) {
			return nil, err
		}
	}
	return store, nil
}

func (s *gitObjects) SetEncodedObject(obj plumbing.EncodedObject) (plumbing.Hash, error) {
	hash := obj.Hash()
	if hash.IsZero() || obj.Type() < plumbing.CommitObject || obj.Type() > plumbing.TagObject {
		return plumbing.ZeroHash, plumbing.ErrInvalidType
	}
	reader, err := obj.Reader()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	sealed := s.v.aead.Seal(nil, nil, append([]byte{byte(obj.Type())}, data...), []byte("git:"+hash.String()))
	return hash, atomicWrite(filepath.Join(s.dir, hash.String()), sealed)
}

func (s *gitObjects) EncodedObject(kind plumbing.ObjectType, hash plumbing.Hash) (plumbing.EncodedObject, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, hash.String()))
	if errors.Is(err, os.ErrNotExist) {
		return nil, plumbing.ErrObjectNotFound
	}
	if err != nil {
		return nil, err
	}
	plain, err := s.v.aead.Open(nil, nil, data, []byte("git:"+hash.String()))
	if err != nil || len(plain) < 1 {
		return nil, errors.New("cannot authenticate cached Git object")
	}
	obj := &plumbing.MemoryObject{}
	obj.SetType(plumbing.ObjectType(plain[0]))
	if kind != plumbing.AnyObject && obj.Type() != kind {
		return nil, plumbing.ErrObjectNotFound
	}
	_, err = obj.Write(plain[1:])
	return obj, err
}

func (s *gitObjects) HasEncodedObject(hash plumbing.Hash) error {
	_, err := os.Stat(filepath.Join(s.dir, hash.String()))
	if errors.Is(err, os.ErrNotExist) {
		return plumbing.ErrObjectNotFound
	}
	return err
}

func (s *gitObjects) EncodedObjectSize(hash plumbing.Hash) (int64, error) {
	obj, err := s.EncodedObject(plumbing.AnyObject, hash)
	if err != nil {
		return 0, err
	}
	return obj.Size(), nil
}

func (s *gitObjects) IterEncodedObjects(kind plumbing.ObjectType) (storer.EncodedObjectIter, error) {
	files, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var hashes []plumbing.Hash
	for _, file := range files {
		hash := plumbing.NewHash(file.Name())
		if hash.IsZero() || hash.String() != file.Name() {
			continue
		}
		if kind != plumbing.AnyObject {
			if _, err := s.EncodedObject(kind, hash); errors.Is(err, plumbing.ErrObjectNotFound) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		hashes = append(hashes, hash)
	}
	return storer.NewEncodedObjectLookupIter(s, kind, hashes), nil
}
