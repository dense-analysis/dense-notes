package notebook

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/markdown"
)

// Two offline edits have different attachments and diagrams. Resolve on the
// other device, then recover both original files from the losing side's ZIP.
func TestRememberedSyncConflictAndRecovery(t *testing.T) {
	s, repository := sshRepository(t)
	peer, device := testBook(t, s), testBook(t, s)
	base := New("weekend")
	base.Title = "Lake itinerary"
	base.Text = "- [x] **Reserve**"
	base = save(t, peer, base)
	syncNow(t, peer)
	syncNow(t, device)

	// Disconnect before restarting so the client can edit offline first.
	if err := device.Configure(Settings{}); err != nil {
		t.Fatal(err)
	}
	key, err := device.DeviceKey()
	if err != nil {
		t.Fatal(err)
	}
	device.Close()
	defer key.Destroy()
	unlock := func() *Book {
		t.Helper()
		b, err := OpenRemembered(device.dir, key, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(b.Close)
		return b
	}
	waitForSync := func(b *Book) {
		t.Helper()
		until := time.Now().Add(15 * time.Second)
		for !strings.HasPrefix(b.Status().Git, "Updated ") {
			if time.Now().After(until) {
				t.Fatal("automatic sync did not finish", b.Status())
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	local := unlock()
	task := markdown.Format(base.Text, len(base.Text), len(base.Text), "enter").Text + "_Pack_"
	table := markdown.ReadTable("| Stop |\n| --- |\n| Dock |")
	if table == nil || !table.Apply("addColumn", 1, 0, "") || !table.Apply("set", 1, 1, "**Map | ticket**") {
		t.Fatal("could not edit table")
	}
	var other bytes.Buffer
	picture := image.NewPaletted(image.Rect(0, 0, 7, 11), color.Palette{color.White, color.Black})
	if err := gif.Encode(&other, picture, nil); err != nil {
		t.Fatal(err)
	}
	edit := func(b *Book, destination string, raw []byte) (string, string) {
		t.Helper()
		path, err := b.AddImage(raw)
		if err != nil {
			t.Fatal(err)
		}
		n := base
		n.Text = task + "\n\n" + table.Markdown() + "\n\n~~~mermaid\nflowchart LR\nA[Dock] --> B[" + destination + "]\n~~~"
		n.Text = markdown.InsertImage(n.Text, len(n.Text), len(n.Text), path).Text
		n.Text = markdown.ResizeImage(n.Text, strings.Index(n.Text, "!["), 65).Text
		return save(t, b, n).Text, path
	}
	original := sampleImage(t)
	leftText, leftPath := edit(local, "Island", original)
	rightText, rightPath := edit(peer, "Cliffs", other.Bytes())
	syncNow(t, peer)
	if err := local.Configure(s); err != nil {
		t.Fatal(err)
	}
	waitForSync(local)
	local.Close()
	syncNow(t, peer)
	versions := peer.Conflicts(base.ID)
	if len(versions) != 2 {
		t.Fatal("expected two versions on the peer", len(versions))
	}
	var keep string
	for _, version := range versions {
		if version.Text == rightText {
			keep = version.ID
		}
	}
	if err := peer.Resolve(versions, []string{keep}); err != nil {
		t.Fatal(err)
	}
	syncNow(t, peer)

	local = unlock()
	waitForSync(local)
	var archive bytes.Buffer
	if err := local.ExportPlaintext(&archive, nil); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil || len(z.File) != 4 {
		t.Fatal("expected two Markdown files and both originals", err)
	}
	for _, tc := range []struct {
		view, text, path string
		image            []byte
	}{
		{"All notes", rightText, rightPath, other.Bytes()},
		{"Trash", leftText, leftPath, original},
	} {
		for _, b := range []*Book{peer, local} {
			notes := b.List(tc.view, "Lake itinerary")
			if len(notes) != 1 || notes[0].HasConflict || notes[0].Text != tc.text {
				t.Fatalf("wrong %s version after sync: %+v", tc.view, notes)
			}
			n := notes[0]
			if markdown.ChecklistSummary(n.Text) != "1 of 2 checked" || !strings.Contains(n.Text, "width=65%") ||
				!strings.Contains(n.Text, "**Map \\| ticket**") {
				t.Fatal("lost formatting or image size", n.Text)
			}
			raw, err := b.Image(tc.path)
			if err != nil || !bytes.Equal(raw, tc.image) {
				t.Fatal("wrong original for "+tc.view, err)
			}
			name := n.ID + ".md"
			checkEncrypted := func(data []byte) {
				t.Helper()
				if !bytes.HasPrefix(data, []byte(noteMagic)) || bytes.Contains(data, []byte("flowchart")) || bytes.Contains(data, []byte(n.Title)) {
					t.Fatal("unencrypted metadata or diagram")
				}
			}
			checkEncrypted(readBytes(t, filepath.Join(b.Folder(), name)))
			if b == peer {
				checkEncrypted([]byte(gitCommand(t, repository, "show", "main:notes/"+name)))
				continue
			}
			md, err := fs.ReadFile(z, "notes/"+name)
			if err != nil || !bytes.Equal(md, encode(n)) {
				t.Fatal("wrong exported Markdown for "+tc.view, err)
			}
			picture, err := fs.ReadFile(z, "notes/"+tc.path)
			if err != nil || !bytes.Equal(picture, tc.image) {
				t.Fatal("wrong exported image for "+tc.view, err)
			}
		}
	}
}

// A peer may be offline during resolution and continue editing a linked
// copy. Both edits must be available in the same conflict picker after sync.
func TestResolutionRacingEditOfLinkedCopy(t *testing.T) {
	for _, first := range []string{"resolution", "edit"} {
		t.Run(first, func(t *testing.T) {
			s, _ := sshRepository(t)
			a, b := testBook(t, s), testBook(t, s)
			n := save(t, a, New())
			n.Text = "First"
			save(t, a, n)
			n.Text = "Second"
			linked := save(t, a, n)
			syncNow(t, a)
			syncNow(t, b)
			if err := a.Resolve(a.Conflicts(n.ID), []string{linked.ID}); err != nil {
				t.Fatal(err)
			}
			linked.Text = "Second updated offline"
			save(t, b, linked)
			if first == "edit" {
				a, b = b, a
			}
			syncNow(t, a)
			syncNow(t, b)
			syncNow(t, a)
			for _, device := range []*Book{a, b} {
				active := device.List("All notes", "")
				if len(active) != 2 {
					t.Fatalf("edits did not survive simultaneous resolution: %+v", active)
				}
				for _, v := range active {
					options := device.Conflicts(v.ID)
					if len(options) != 2 {
						t.Fatalf("wanted the two active versions in the picker, got %+v", options)
					}
					var kept, edited bool
					for _, option := range options {
						kept = kept || option.Text == "Second"
						edited = edited || option.Text == "Second updated offline"
					}
					if !kept || !edited || !v.HasConflict {
						t.Fatalf("conflict versions are no longer linked: %+v", device.snapshot())
					}
				}
			}
		})
	}
}
