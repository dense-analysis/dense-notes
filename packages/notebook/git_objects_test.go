package notebook

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
)

func TestEncryptedObjectCache(t *testing.T) {
	b := testBook(t, Settings{})
	path := gitPath(b.dir, b.Settings())
	repo, err := openGitObjects(path, b.vault)
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("Legacy note contents")
	hash, err := putBlob(repo, secret)
	if err != nil {
		t.Fatal(err)
	}
	other, err := putBlob(repo, []byte("Another note"))
	if err != nil {
		t.Fatal(err)
	}
	// Recreate all transient state. Objects must remain accessible by
	// Git ID without storing or refetching their plaintext.
	repo, err = openGitObjects(path, b.vault)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readBlob(repo, hash)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatal("cached data missing after restart", err)
	}
	if size, err := repo.Storer.EncodedObjectSize(hash); err != nil || size != int64(len(secret)) {
		t.Fatal("wrong cached blob size", size, err)
	}
	if _, err := repo.Storer.EncodedObject(plumbing.TreeObject, hash); !errors.Is(err, plumbing.ErrObjectNotFound) {
		t.Fatal("wrong object type", err)
	}
	iter, err := repo.Storer.IterEncodedObjects(plumbing.BlobObject)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	err = iter.ForEach(func(o plumbing.EncodedObject) error {
		count++
		return nil
	})
	if err != nil || count != 2 {
		t.Fatal("wrong cached blob count", count, err)
	}
	file := filepath.Join(path+".cache", hash.String())
	data := readBytes(t, file)
	if bytes.Contains(data, secret) {
		t.Fatal("plaintext in Git cache")
	}
	putBytes(t, filepath.Join(path+".cache", other.String()), data)
	data[len(data)-1] ^= 1
	putBytes(t, file, data)
	for _, id := range []plumbing.Hash{hash, other} {
		if _, err := readBlob(repo, id); err == nil {
			t.Fatal("accepted modified or misplaced object")
		}
	}
}
