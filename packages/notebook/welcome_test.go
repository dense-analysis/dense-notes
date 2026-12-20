package notebook

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dense.notes/packages/diagrams"
	"dense.notes/packages/markdown"
)

func TestWelcomeShowcase(t *testing.T) {
	b, err := OpenApp(t.TempDir(), testPassword, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	notes := b.List("All notes", "")
	if len(notes) != 1 || !same(notes[0], initialWelcome()) {
		t.Fatal("expected exactly one editable guide")
	}
	text := notes[0].Text
	if markdown.ChecklistSummary(text) != "1 of 3 checked" ||
		!slices.Equal(markdown.Images(text), []string{welcomeImage}) {
		t.Fatal("missing interactive checklist or local picture")
	}
	kinds := make(map[string]bool)
	for _, block := range markdown.Parse(text) {
		kinds[block.Kind] = true
		switch block.Kind {
		case "image":
			if block.Width != 85 || block.Image != welcomeImage {
				t.Fatal("picture lost its size or path")
			}
		case "mermaid":
			if _, err := diagrams.Render(block.Runs[0].Text); err != nil {
				t.Fatalf("diagram preview: %v", err)
			}
		case "table":
			if len(block.Rows) != 4 || len(block.Rows[0]) != 3 {
				t.Fatal("route table incomplete")
			}
		case "item":
			if block.Marker == "[1]" {
				kinds["footnote"] = true
			}
		}
	}
	for _, kind := range []string{"heading", "image", "task", "table", "mermaid", "item", "quote", "code", "rule", "footnote"} {
		if !kinds[kind] {
			t.Errorf("missing %s example", kind)
		}
	}
	var buf bytes.Buffer
	if err := b.ExportPlaintext(&buf, nil); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		path, magic string
		plain       []byte
	}{
		{welcomeID + ".md", noteMagic, encode(notes[0])},
		{welcomeImage, imageMagic, welcomePicture},
	} {
		data, err := os.ReadFile(filepath.Join(b.Folder(), entry.path))
		if err != nil || !bytes.HasPrefix(data, []byte(entry.magic)) || bytes.Contains(data, entry.plain) {
			t.Fatalf("expected encrypted %s: %v", entry.path, err)
		}
		exported, err := fs.ReadFile(z, "notes/"+entry.path)
		if err != nil || !bytes.Equal(exported, entry.plain) {
			t.Fatalf("bad export of %s: %v", entry.path, err)
		}
	}
}

func TestWelcomeUpgrade(t *testing.T) {
	old := initialWelcome()
	old.Text = previousWelcome
	for _, action := range []string{"untouched", "original", "slider", "edited", "pinned", "deleted", "collision"} {
		t.Run(action, func(t *testing.T) {
			b := testBook(t, Settings{})
			n := old
			switch action {
			case "slider":
				n.Text = sliderWelcome
			case "original":
				prefix, _, _ := strings.Cut(previousWelcome, " Use the same notebook")
				n.Text = prefix + " Your Markdown files are plain text.\n"
			case "edited":
				n.Text += "My own tips"
			case "pinned":
				n.Pinned = true
			case "collision":
				dir, err := b.imageDir(true)
				if err != nil {
					t.Fatal(err)
				}
				sealed := b.vault.sealImage(welcomeImage, sampleImage(t))
				if err := atomicWrite(filepath.Join(dir, filepath.Base(welcomeImage)), sealed); err != nil {
					t.Fatal(err)
				}
			}
			if action != "deleted" {
				if err := b.write(n); err != nil {
					t.Fatal(err)
				}
			} else {
				n = Note{}
			}
			key, err := b.DeviceKey()
			if err != nil {
				t.Fatal(err)
			}
			defer clear(key)
			b.Close()
			app, err := OpenRemembered(b.dir, key, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			if action == "untouched" || action == "original" || action == "slider" {
				n = initialWelcome()
				data, err := app.Image(welcomeImage)
				if err != nil || !bytes.Equal(data, welcomePicture) {
					t.Fatal("missing original welcome image", err)
				}
			} else if action == "collision" {
				data, err := app.Image(welcomeImage)
				if err != nil || !bytes.Equal(data, sampleImage(t)) {
					t.Fatal("overwrote an unrelated attachment", err)
				}
			} else if _, err := app.Image(welcomeImage); !os.IsNotExist(err) {
				t.Fatal("added image to a customized or removed guide", err)
			}
			if !same(app.notes[welcomeID], n) {
				t.Fatal("incorrect guide after restart")
			}
		})
	}
}

func TestWelcomeUpgradeSync(t *testing.T) {
	s, repo := sshRepository(t)
	peer, fresh := testBook(t, s), testBook(t, s)
	old := initialWelcome()
	old.Text = previousWelcome
	if err := peer.write(old); err != nil {
		t.Fatal(err)
	}
	syncNow(t, peer)
	if err := fresh.writeWelcome(); err != nil {
		t.Fatal(err)
	}
	syncNow(t, fresh)
	head := gitCommand(t, repo, "rev-parse", "main")
	syncNow(t, peer)
	syncNow(t, fresh)
	got, err := peer.Image(welcomeImage)
	if err != nil || !bytes.Equal(got, welcomePicture) || !same(peer.notes[welcomeID], initialWelcome()) ||
		len(peer.notes) != 1 || len(fresh.notes) != 1 || gitCommand(t, repo, "rev-parse", "main") != head {
		t.Fatal("the guide upgrade failed to converge", err)
	}
}

func TestWelcomeUpgradePreservesConcurrentChanges(t *testing.T) {
	old := initialWelcome()
	old.Text = previousWelcome
	for _, action := range []string{"edited", "deleted"} {
		for _, remoteUpgrade := range []bool{true, false} {
			b := testBook(t, Settings{})
			user := old
			user.Text = "My edits on the other device"
			if action == "deleted" {
				user = Note{}
			}
			local, remote := initialWelcome(), user
			if remoteUpgrade {
				local, remote = remote, local
			}
			if local.ID != "" {
				if err := b.write(local); err != nil {
					t.Fatal(err)
				}
			}
			changes := map[string]Note{}
			if remote.ID != "" {
				changes[remote.ID] = remote
			}
			if err := b.merge(map[string]Note{welcomeID: old}, changes); err != nil {
				t.Fatal(err)
			}
			if !same(b.notes[welcomeID], user) || len(b.notes) > 1 {
				t.Fatalf("lost %s guide or created a conflict (remote upgrade %v)", action, remoteUpgrade)
			}
		}
	}
}
