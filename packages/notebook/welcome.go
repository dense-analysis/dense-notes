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

//go:embed welcome-v1.md
var previousWelcome string

//go:embed welcome-v2.md
var sliderWelcome string

func initialWelcome() Note {
	return Note{ID: welcomeID, Tags: []string{"Guide"}, Title: "Welcome to Dense Notes", Text: welcome, Updated: 1}
}

func isPreviousWelcome(n Note) bool {
	if n.ID != welcomeID || n.Updated != 1 {
		return false
	}
	if n.Text != previousWelcome && n.Text != sliderWelcome {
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
