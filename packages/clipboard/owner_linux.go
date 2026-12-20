//go:build cgo && !android

package clipboard

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// Resolve GTK 3 only in the clipboard owner. The editor itself needs no
// GTK headers, GTK main loop or additional shared library at startup.
typedef struct { const char *target; unsigned flags, info; } Target;
typedef struct { const char *plain, *html; const unsigned char *image; int size; } Selection;
typedef void (*Provider)(void *, void *, unsigned, void *);
typedef void (*Release)(void *, void *);
static void (*gtk_main_quit)(void);
static void *(*gtk_selection_data_get_target)(void *);
static void (*gtk_selection_data_set)(void *, void *, int, const unsigned char *, int);

static void provide(void *clipboard, void *data, unsigned type, void *user) {
    Selection *contents = user;
    const char *value = type ? contents->html : contents->plain;
    gtk_selection_data_set(data, gtk_selection_data_get_target(data), 8,
        type == 2 ? contents->image : (const unsigned char *)value,
        type == 2 ? contents->size : strlen(value));
}

static void release(void *clipboard, void *user) { gtk_main_quit(); }

static int serveClipboard(const char *plain, const char *html, const void *image, int size) {
    void *lib = dlopen("libgtk-3.so.0", RTLD_NOW | RTLD_LOCAL);
    if (!lib) return 1;
    #define LOAD(fn) if (!(fn = dlsym(lib, #fn))) return 1
    #define RESOLVE(ret, fn, args) ret (*fn)args; LOAD(fn)
    LOAD(gtk_main_quit);
    LOAD(gtk_selection_data_get_target);
    LOAD(gtk_selection_data_set);
    RESOLVE(int, gtk_init_check, (int *, char ***));
    RESOLVE(void, gtk_main, (void));
    RESOLVE(void *, gtk_clipboard_get, (void *));
    RESOLVE(int, gtk_clipboard_set_with_data, (void *, const Target *, unsigned, Provider, Release, void *));
    RESOLVE(void *, gdk_atom_intern_static_string, (const char *));
    RESOLVE(void *, gdk_display_get_default, (void));
    RESOLVE(const char *, gdk_display_get_name, (void *));
    RESOLVE(void, gdk_display_sync, (void *));
    RESOLVE(void, gtk_widget_destroy, (void *));
    if (!gtk_init_check(NULL, NULL)) return 1;
    void *display = gdk_display_get_default();
    void *surface = NULL;
    const char *socket = getenv("WAYLAND_DISPLAY");
    if (socket && !strcmp(socket, gdk_display_get_name(display))) {
        // Wayland rejects a replacement selection without a current
        // seat serial. Obtain it on a temporary, transparent surface.
        RESOLVE(void *, gtk_window_new, (int));
        RESOLVE(void, gtk_window_set_decorated, (void *, int));
        RESOLVE(void, gtk_window_set_default_size, (void *, int, int));
        RESOLVE(void, gtk_window_set_skip_taskbar_hint, (void *, int));
        RESOLVE(void, gtk_widget_set_opacity, (void *, double));
        RESOLVE(void, gtk_widget_show, (void *));
        RESOLVE(int, gtk_window_is_active, (void *));
        RESOLVE(int, gtk_main_iteration_do, (int));
        surface = gtk_window_new(0);
        gtk_window_set_decorated(surface, 0);
        gtk_window_set_default_size(surface, 1, 1);
        gtk_window_set_skip_taskbar_hint(surface, 1);
        gtk_widget_set_opacity(surface, 0);
        gtk_widget_show(surface);
        while (!gtk_window_is_active(surface)) gtk_main_iteration_do(1);
    }
    #undef RESOLVE
    #undef LOAD
    void *clipboard = gtk_clipboard_get(gdk_atom_intern_static_string("CLIPBOARD"));
    Target targets[] = {
        {"image/png", 0, 2}, {"text/html", 0, 1}, {"UTF8_STRING", 0, 0}, {"text/plain;charset=utf-8", 0, 0},
        {"text/plain", 0, 0}
    };
    Selection selection = {plain, html, image, size};
    int skip = size == 0;
    if (!clipboard || !gtk_clipboard_set_with_data(clipboard, targets + skip,
            sizeof(targets)/sizeof(targets[0]) - skip, provide, release, &selection)) return 1;
    if (surface) gtk_widget_destroy(surface);
    gdk_display_sync(display);
    // Acknowledge ownership. Exit once another application takes over.
    putchar('1');
    fflush(stdout);
    gtk_main();
    return 0;
}
*/
import "C"

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const clipboardOwner = "--dense-notes-clipboard-owner"

func init() {
	offerClipboard = offerSelection
	if len(os.Args) == 2 && os.Args[1] == clipboardOwner {
		data, err := io.ReadAll(os.Stdin)
		plain, rest, ok := bytes.Cut(data, []byte{0})
		rich, image, more := bytes.Cut(rest, []byte{0})
		if err != nil || !ok || !more {
			os.Exit(1)
		}
		os.Exit(int(C.serveClipboard(C.CString(string(plain)), C.CString(string(rich)), C.CBytes(image), C.int(len(image)))))
	}
}

// X11 and Wayland request each format lazily, possibly after the editor
// closes. Serve from a separate process as wl-copy and xclip do. The
// selection only travels through an anonymous pipe, never argv or a file.
func offerSelection(plain, rich string, image []byte) error {
	cmd := exec.Command("/proc/self/exe", clipboardOwner)
	cmd.Stdin = io.MultiReader(strings.NewReader(plain), strings.NewReader("\x00"), strings.NewReader(rich), strings.NewReader("\x00"), bytes.NewReader(image))
	ready, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	ack := make(chan bool, 1)
	go func() {
		var response [1]byte
		_, err := io.ReadFull(ready, response[:])
		ack <- err == nil && response[0] == '1'
		_ = cmd.Wait()
	}()
	select {
	case ok := <-ack:
		if ok {
			return nil
		}
	case <-time.After(time.Second):
		_ = cmd.Process.Kill()
	}
	return errors.New("could not own the clipboard")
}
