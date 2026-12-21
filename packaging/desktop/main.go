// Build the native desktop application with smaller embedded resources.
// The standard go build remains usable without this packaging step.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

func main() {
	output := flag.String("o", "out/dense-notes", "output file")
	arch := flag.String("arch", runtime.GOARCH, "target architecture")
	target := flag.String("os", runtime.GOOS, "target OS")
	flag.Parse()
	if err := build(*target, *arch, *output); err != nil {
		log.Fatal(err)
	}
}

// Stage a private copy of each affected dependency. Never write to
// GOMODCACHE, the source tree or the application's go.mod and go.sum.
func stage(module, dir string, subdirs ...string) error {
	lookup := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", module)
	lookup.Stderr = os.Stderr
	src, err := lookup.Output()
	if err != nil {
		return err
	}
	source := strings.TrimSpace(string(src))
	if source == "" {
		return fmt.Errorf("module %s has not been downloaded", module)
	}
	if len(subdirs) == 0 {
		return os.CopyFS(dir, os.DirFS(source))
	}
	for _, sub := range subdirs {
		if err = os.CopyFS(filepath.Join(dir, sub), os.DirFS(filepath.Join(source, sub))); err != nil {
			return err
		}
	}
	return copyFile(source, dir, "go.mod")
}

func copyFile(src, dst, name string) error {
	data, err := os.ReadFile(filepath.Join(src, name))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dst, name), data, 0600)
}

// Keep the Wayland surface current between paints on Fyne's locked UI
// thread. Some EGL drivers defer a resize of a detached surface until
// after the next swap. Conversely, binding during every resize can make
// Mesa allocate a buffer at the first intermediate size. Linux's
// platformResize only needs layout. GLFW detaches on window destruction.
func patchWaylandGL(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	const bind = `	w.RunWithContext(func() {
		w.platformResize(canvasSize)
	})`
	const detach = `	w.DetachCurrentContext()`
	if bytes.Count(src, []byte(bind)) != 1 || bytes.Count(src, []byte(detach)) != 1 {
		return fmt.Errorf("review Wayland resize handling in %s", path)
	}
	const layout = `	if build.IsWayland {
		w.platformResize(canvasSize)
		return
	}
`
	const release = `	if !build.IsWayland {
		w.DetachCurrentContext()
	}`
	src = bytes.Replace(src, []byte(bind), []byte(layout+bind), 1)
	src = bytes.Replace(src, []byte(detach), []byte(release), 1)
	return os.WriteFile(path, src, 0644)
}

// Only the public registration for an installed desktop app belongs
// in a build. Reject shell or linker syntax in the build environment.
func driveFlags() (string, error) {
	id, secret := os.Getenv("DENSE_NOTES_GOOGLE_CLIENT_ID"), os.Getenv("DENSE_NOTES_GOOGLE_CLIENT_SECRET")
	if id == "" && secret == "" {
		return "", nil
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]+\.apps\.googleusercontent\.com$`).MatchString(id) ||
		!regexp.MustCompile(`^[a-zA-Z0-9_-]*$`).MatchString(secret) {
		return "", fmt.Errorf("invalid Google desktop OAuth registration")
	}
	const prefix = " -X dense.notes/packages/notebook.desktopGoogleClient"
	return prefix + "ID=" + id + prefix + "Secret=" + secret, nil
}

func build(target, arch, output string) error {
	if err := os.MkdirAll("out", 0755); err != nil {
		return err
	}
	// A stable module path makes normal rebuilds reproducible. Give a
	// concurrent builder its own directory and leave other builds alone.
	work := "out/.desktop-build"
	if err := os.Mkdir(work, 0700); err != nil {
		work, err = os.MkdirTemp("out", ".desktop-build-")
		if err != nil {
			return err
		}
	}
	defer os.RemoveAll(work)
	const fyne = "fyne.io/fyne/v2"
	const gl = "github.com/go-gl/gl"
	download := exec.Command("go", "mod", "download", fyne, gl)
	download.Stderr = os.Stderr
	if err := download.Run(); err != nil {
		return err
	}
	ui := work + "/fyne"
	bindings := work + "/gl"
	if err := stage(fyne, ui); err != nil {
		return err
	}
	if target == "linux" {
		if err := patchWaylandGL(filepath.Join(ui, "internal/driver/glfw/window.go")); err != nil {
			return err
		}
	}
	if err := stage(gl, bindings, "v2.1/gl", "v3.1/gles2"); err != nil {
		return err
	}
	if err := packFonts(filepath.Join(ui, "theme")); err != nil {
		return err
	}
	if err := trimGL(bindings); err != nil {
		return err
	}

	mod, err := os.ReadFile("go.mod")
	if err != nil {
		return err
	}
	mod = fmt.Appendf(mod, "\nreplace %s => ./%s\nreplace %s => ./%s\n", fyne, ui, gl, bindings)
	if err = os.WriteFile(filepath.Join(work, "go.mod"), mod, 0600); err != nil {
		return err
	}
	if err = copyFile(".", work, "go.sum"); err != nil {
		return err
	}

	flags, err := driveFlags()
	if err != nil {
		return err
	}
	ld := "-s -w" + flags
	if target == "windows" {
		ld += " -H windowsgui"
	}
	cmd := exec.Command("go", "build",
		"-modfile="+filepath.Join(work, "go.mod"), "-trimpath", "-tags=release,migrated_fynedo", "-ldflags="+ld,
		"-o", output, "./cmd/dense-notes")
	cmd.Env = append(os.Environ(), "GOARCH="+arch, "GOOS="+target)
	if target == "linux" && (arch == "amd64" || arch == "arm64") && os.Getenv("GOEXPERIMENT") == "" {
		cmd.Env = append(cmd.Env, "GOEXPERIMENT=runtimesecret")
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
