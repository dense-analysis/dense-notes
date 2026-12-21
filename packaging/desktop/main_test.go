package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCoreBindings(t *testing.T) {
	source := []byte(`var (
	gpLoad C.GPLOAD
	gpOptionalEXT C.GPOPTIONALEXT
)
func Load() {
	C.load(gpLoad)
}
func OptionalEXT() {
	C.optional(gpOptionalEXT)
}
func InitWithProcAddrFunc(getProcAddr func(string) unsafe.Pointer) error {
	gpLoad = (C.GPLOAD)(getProcAddr("glLoad"))
	if gpLoad == nil {
		return errors.New("glLoad")
	}
	gpOptionalEXT = (C.GPOPTIONALEXT)(getProcAddr("glOptionalEXT"))
	return nil
}
`)
	if _, err := coreBindings(source, 2); err == nil {
		t.Fatal("accepted changed driver requirements")
	}
	trimmed, err := coreBindings(source, 1)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(trimmed, []byte("Optional")) || bytes.Count(trimmed, []byte("gpLoad")) != 4 || !bytes.Contains(trimmed, []byte("func Load()")) {
		t.Fatal(string(trimmed))
	}
}

func TestPackFonts(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "font"), 0700); err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte{0, 255, 127, 1, 2}, 1024)
	for _, name := range []string{"emoji", "fonts"} {
		file := filepath.Join(dir, "font", name+".ttf")
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		decl := "//go:embed font/" + name + ".ttf\nvar " + name + " []byte\n"
		if err := os.WriteFile(filepath.Join(dir, "bundled-"+name+".go"), []byte(decl), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := packFonts(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"emoji", "fonts"} {
		packed, err := os.ReadFile(filepath.Join(dir, "font", name+".ttf.z"))
		if err != nil || len(packed) >= len(data) || !bytes.Equal(unpackFont(string(packed), len(data)), data) {
			t.Fatal("font did not round-trip", err)
		}
		code, err := os.ReadFile(filepath.Join(dir, "bundled-"+name+".go"))
		if err != nil || !bytes.Contains(code, []byte("var "+name+" = unpackFont("+name+"Packed, 5120)")) {
			t.Fatal("bad resource declaration", err)
		}
	}
	if err := packFonts(dir); err == nil {
		t.Fatal("did not detect unexpected embed syntax")
	}
}

func TestDesktopGoogleRegistration(t *testing.T) {
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", "")
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_SECRET", "")
	if got, err := driveFlags(); err != nil || got != "" {
		t.Fatal("unconfigured build needs no registration")
	}
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", "client-123.apps.googleusercontent.com")
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_SECRET", "GOCSPX-example")
	if got, err := driveFlags(); err != nil || got != " -X dense.notes/packages/notebook.desktopGoogleClientID=client-123.apps.googleusercontent.com -X dense.notes/packages/notebook.desktopGoogleClientSecret=GOCSPX-example" {
		t.Fatal("invalid desktop registration flags")
	}
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_SECRET", "invalid -X more")
	if _, err := driveFlags(); err == nil {
		t.Fatal("unsafe flag accepted")
	}
}
