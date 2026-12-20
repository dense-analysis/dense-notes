// Test only. Observe the three libwayland-egl calls GLFW loads at runtime.
// Mesa can present the right buffer even when resizing a detached surface,
// masking a one-frame delay on other drivers.
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <EGL/egl.h>
#include <wayland-egl.h>

static void *platform;

static void *lookup(const char *name) {
    if (!platform)
        platform = dlopen("libwayland-egl.so", RTLD_NOW | RTLD_LOCAL);
    void *fn = platform ? dlsym(platform, name) : NULL;
    if (!fn) {
        fprintf(stderr, "Cannot load %s: %s\n", name, dlerror());
        exit(1);
    }
    return fn;
}

struct wl_egl_window *wl_egl_window_create(struct wl_surface *surface, int w, int h) {
    __typeof__(&wl_egl_window_create) create = lookup("wl_egl_window_create");
    return create(surface, w, h);
}

void wl_egl_window_resize(struct wl_egl_window *win, int w, int h, int x, int y) {
    __typeof__(&wl_egl_window_resize) resize = lookup("wl_egl_window_resize");
    fprintf(stderr, "EGL resize %s\n",
            eglGetCurrentSurface(EGL_DRAW) == EGL_NO_SURFACE ? "detached" : "current");
    resize(win, w, h, x, y);
}

void wl_egl_window_destroy(struct wl_egl_window *win) {
    __typeof__(&wl_egl_window_destroy) destroy = lookup("wl_egl_window_destroy");
    destroy(win);
}
