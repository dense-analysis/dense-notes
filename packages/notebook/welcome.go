package notebook

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
)

// Every installation uses the same IDs and original bytes. The ciphertext
// belongs to the device vault, just like an image inserted by the user.
const welcomeID = "2e965580-4b54-4c25-97d6-bb7c12dd36ba"
const welcomeImage = "images/9551c555-9ed6-4dec-a0f6-9c994ca4b672.png"

//go:embed welcome.md
var welcome string

//go:embed welcome.png
var welcomePicture []byte

// Recognize untouched editions by their exact content without bundling
// obsolete instructions in the application.
var previousGuides = map[string]bool{
	"a727c98333b8b14319d09657e9fcb8e517903b00d7ae5eb669c1c7bbf58e8697": true,
	"817e078b1f33956208f00255da56c08159d6b90e6b38628e3689a87bb786c586": true,
	"de468f062a7de36bb2b1518a5c5d48f087ab8cf451e30be46801a7f0dd30518d": true,
}

func initialWelcome() Note {
	return Note{ID: welcomeID, Tags: []string{"Guide"}, Title: "Welcome to Dense Notes", Text: welcome, Updated: 1}
}

func isPreviousWelcome(n Note) bool {
	if n.ID != welcomeID || n.Updated != 1 {
		return false
	}
	if !previousGuides[revisionID([]byte(n.Text))] {
		return false
	}
	n.Text = welcome
	return same(n, initialWelcome())
}

func (b *Book) writeWelcome() error {
	// Finish the attachment before publishing its link. A retry may find
	// the original already present, but must never replace a different file.
	data, err := b.Image(welcomeImage)
	switch {
	case errors.Is(err, os.ErrNotExist):
		dir, err := b.imageDir(true)
		if err != nil {
			return err
		}
		sealed := b.vault.sealImage(welcomeImage, welcomePicture)
		if err := atomicWrite(filepath.Join(dir, filepath.Base(welcomeImage)), sealed); err != nil {
			return err
		}
	case err != nil:
		return err
	case !bytes.Equal(data, welcomePicture):
		return errors.New("conflicting welcome image")
	}
	return b.write(initialWelcome())
}
