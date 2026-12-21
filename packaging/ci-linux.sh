#!/bin/sh
set -eu

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

# Share one desktop build across the SSH test, install and AppImage.
# Keep both X11 launches off the developer's Wayland session.
unset WAYLAND_DISPLAY WAYLAND_SOCKET
export XDG_SESSION_TYPE=x11 XDG_RUNTIME_DIR="$stage"
xvfb-run -a make desktop-check install appimage PREFIX=/usr DESTDIR="$stage"
cmp out/dense-notes "$stage/usr/bin/dense-notes"
desktop-file-validate "$stage/usr/share/applications/app.densenotes.desktop"

# Run Weston against the same image without rebuilding it.
sh packaging/check-wayland.sh
image="$PWD/out/DenseNotes-$(uname -m).AppImage"
(cd "$stage" && "$image" --appimage-extract)
app="$stage/squashfs-root"
desktop-file-validate "$app/app.densenotes.desktop"
test -x "$app/AppRun"
test -s "$app/.DirIcon"
cmp packages/icons/logo.svg "$app/app.densenotes.svg"
cmp out/dense-notes "$app/AppRun"
DENSE_TEST_DESKTOP="$app/AppRun" xvfb-run -a \
    go test -count=1 -v -run '^TestDesktopRoundTrip$' ./packages/notebook
