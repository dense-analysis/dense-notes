package main

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

//go:embed unpack.go
var decoder []byte

var embedFont = regexp.MustCompile(`(?m)^//go:embed (font/[a-zA-Z0-9_.-]+)\nvar (\w+) \[\]byte$`)

// Replace only the embed declarations. Keep Fyne's resource names,
// StaticResource values, fallback order and the full original font data.
func packFonts(theme string) error {
	for _, name := range []string{"bundled-emoji.go", "bundled-fonts.go"} {
		path := filepath.Join(theme, name)
		code, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		matches := embedFont.FindAllSubmatch(code, -1)
		if len(matches) == 0 || len(matches) != bytes.Count(code, []byte("//go:embed ")) {
			return fmt.Errorf("unexpected Fyne font declarations in %s", name)
		}
		for _, m := range matches {
			file := filepath.Join(theme, string(m[1]))
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			var packed bytes.Buffer
			w, _ := zlib.NewWriterLevel(&packed, zlib.BestCompression)
			if _, err = w.Write(raw); err != nil {
				return err
			}
			if err = w.Close(); err != nil {
				return err
			}
			if !bytes.Equal(unpackFont(packed.String(), len(raw)), raw) {
				return fmt.Errorf("font changed: %s", file)
			}
			if err = os.WriteFile(file+".z", packed.Bytes(), 0600); err != nil {
				return err
			}
			decl := fmt.Sprintf("//go:embed %s.z\nvar %[2]sPacked string\nvar %[2]s = unpackFont(%[2]sPacked, %d)", m[1], m[2], len(raw))
			code = bytes.Replace(code, m[0], []byte(decl), 1)
		}
		if err = os.WriteFile(path, code, 0600); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(theme, "unpack.go"), bytes.Replace(decoder, []byte("package main"), []byte("package theme"), 1), 0600)
}
