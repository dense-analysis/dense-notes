package notebook

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"dense.notes/packages/markdown"
)

type fixtureLFS struct {
	objects            map[string][]byte
	uploads, downloads int
	fail, corrupt      bool
}

func (l *fixtureLFS) upload(_ context.Context, data []byte) error {
	l.uploads++
	if l.fail {
		return errors.New("LFS unavailable")
	}
	fields := pointerRE.FindSubmatch(pointer(data))
	l.objects[string(fields[1])] = bytes.Clone(data)
	return nil
}

func (l *fixtureLFS) download(_ context.Context, oid string, size int64) ([]byte, error) {
	l.downloads++
	data := bytes.Clone(l.objects[oid])
	if int64(len(data)) != size || l.fail {
		return nil, errors.New("missing LFS object")
	}
	if l.corrupt {
		data[0] ^= 1
	}
	return data, nil
}

func TestEncryptedImageSync(t *testing.T) {
	for _, mode := range []string{"ordinary", "LFS", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			s, dir := sshRepository(t)
			key, err := auth(t.TempDir(), s)
			if err != nil {
				t.Fatal(err)
			}
			a, b := testBook(t, s), testBook(t, s)
			fixture := &fixtureLFS{objects: map[string][]byte{}, fail: mode == "fallback"}
			var lfs imageLFS
			if mode != "ordinary" {
				lfs = fixture
			}
			sync := func(book *Book) error { return book.syncRepository(t.Context(), s, key, lfs) }
			mustSync := func(book *Book) {
				t.Helper()
				if err := sync(book); err != nil {
					t.Fatal(err)
				}
			}
			n, path := attach(t, a, New())
			mustSync(a)
			raw := sampleImage(t)
			blob := []byte(gitCommand(t, dir, "show", "main:notes/"+path))
			if bytes.Contains(blob, raw) {
				t.Fatal("Git got original image")
			}
			if mode == "LFS" {
				fields := pointerRE.FindSubmatch(blob)
				if fields == nil {
					t.Fatal("missing pointer")
				}
				data := fixture.objects[string(fields[1])]
				if bytes.Contains(data, raw) || !bytes.HasPrefix(data, []byte(imageMagic)) {
					t.Fatal("LFS got plaintext")
				}
				if !strings.Contains(gitCommand(t, dir, "show", "main:notes/images/.gitattributes"), "filter=lfs") {
					t.Fatal("missing attributes")
				}
				fixture.corrupt = true
				if sync(b) == nil || len(b.notes) > 0 {
					t.Fatal("bad LFS download published a note")
				}
				fixture.corrupt = false
			} else if !bytes.HasPrefix(blob, []byte(imageMagic)) {
				t.Fatal("expected Git blob")
			}
			mustSync(b)
			b = reopen(t, b)
			if data, err := b.Image(path); err != nil || !bytes.Equal(raw, data) {
				t.Fatal("offline image unavailable", err)
			}
			transfers := fixture.downloads + fixture.uploads
			n.Text = markdown.ResizeImage(n.Text, 0, 50).Text
			save(t, b, n)
			mustSync(b)
			mustSync(a)
			if got := gitCommand(t, dir, "diff", "--name-only", "main^", "main"); got != "notes/"+n.ID+".md\n" {
				t.Fatalf("resize changed unrelated files %q", got)
			}
			if fixture.downloads+fixture.uploads != transfers {
				t.Fatal("resize moved image bytes")
			}
			if !strings.Contains(a.notes[n.ID].Text, "width=50%") {
				t.Fatal("resize not synced")
			}
			// Divergent edits keep attachments from both sides and can be resolved.
			left, leftPath := attach(t, a, a.notes[n.ID])
			_, rightPath := attach(t, b, b.notes[n.ID])
			mustSync(a)
			mustSync(b)
			mustSync(a)
			versions := a.Conflicts(left.ID)
			if len(versions) != 2 {
				t.Fatal("did not keep image conflict")
			}
			for _, book := range []*Book{a, b} {
				for _, p := range []string{leftPath, rightPath} {
					if data, err := book.Image(p); err != nil || !bytes.Equal(data, raw) {
						t.Fatal("missing conflict image", err)
					}
				}
			}
			if err := a.Resolve(versions, []string{versions[0].ID}); err != nil {
				t.Fatal(err)
			}
			mustSync(a)
			mustSync(b)
			if len(b.List("Trash", "")) != 1 {
				t.Fatal("lost rejected version")
			}
			if err := b.Delete(b.List("Trash", "")[0]); err != nil {
				t.Fatal(err)
			}
			mustSync(b)
			mustSync(a)
			entries := gitCommand(t, dir, "ls-tree", "-r", "--name-only", "main", "notes/images")
			if strings.Count(entries, ".png") != 2 {
				t.Fatal("expected only referenced images", entries)
			}
		})
	}
}

type interruptedLFS struct {
	*fixtureLFS
	cancelUpload, cancelDownload context.CancelFunc
}

func (l *interruptedLFS) upload(ctx context.Context, data []byte) error {
	err := l.fixtureLFS.upload(ctx, data)
	if l.cancelUpload != nil {
		l.cancelUpload()
		l.cancelUpload = nil
	}
	return err
}
func (l *interruptedLFS) download(ctx context.Context, oid string, size int64) ([]byte, error) {
	data, err := l.fixtureLFS.download(ctx, oid, size)
	if l.cancelDownload != nil {
		l.cancelDownload()
		l.cancelDownload = nil
	}
	return data, err
}

func TestInterruptedImageBatch(t *testing.T) {
	s, _ := sshRepository(t)
	key, err := auth(t.TempDir(), s)
	if err != nil {
		t.Fatal(err)
	}
	l := &interruptedLFS{fixtureLFS: &fixtureLFS{objects: map[string][]byte{}}}
	a, b := testBook(t, s), testBook(t, s)
	// The sending device has to re-encrypt local files for the branch.
	syncNow(t, b)
	syncNow(t, a)
	n, _ := attach(t, a, New())
	_, _ = attach(t, a, n)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	l.cancelUpload = cancel
	if !errors.Is(a.syncRepository(ctx, s, key, l), context.Canceled) {
		t.Fatal("expected upload interruption")
	}
	if err := a.syncRepository(t.Context(), s, key, l); err != nil {
		t.Fatal(err)
	}
	if l.uploads != 2 {
		t.Fatal("uploaded a completed object again", l.uploads)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	l.cancelDownload = cancel
	if !errors.Is(b.syncRepository(ctx, s, key, l), context.Canceled) || len(b.notes) != 0 {
		t.Fatal("expected interruption before merge")
	}
	if err := b.syncRepository(t.Context(), s, key, l); err != nil {
		t.Fatal(err)
	}
	if len(b.notes) != 1 || l.downloads != 2 {
		t.Fatal("did not resume interrupted transfer", l.downloads)
	}
}
