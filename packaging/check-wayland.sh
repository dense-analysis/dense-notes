#!/bin/sh
# Run only in a dedicated virtual X display. Weston provides a Wayland seat
# and the test sends input to that nested compositor, never to the host.
set -eu
export PATH="/usr/bin:$PATH"
if [ "${1:-}" != --nested ]; then
    unset WAYLAND_DISPLAY
    exec xvfb-run -a -s "-screen 0 1600x1000x24" \
        dbus-run-session -- sh "$0" --nested
fi

work=$(mktemp -d)
export XDG_RUNTIME_DIR="$work" XDG_CONFIG_HOME="$work/config"
export DENSE_NOTES_HOME="$work/book" XDG_DATA_HOME="$work/data"
export WAYLAND_DISPLAY=dense-test XDG_SESSION_TYPE=wayland
export LIBGL_ALWAYS_SOFTWARE=1
cleanup() {
    if [ -n "${app:-}" ]; then kill "$app" 2>/dev/null || true; fi
    if [ -n "${compositor:-}" ]; then kill "$compositor" 2>/dev/null || true; fi
    rm -rf "$work"
}
trap cleanup EXIT

# Wait for the client to present frames before sending input.
wait_for() {
    tries=0
    until "$@" 2>/dev/null; do
        tries=$((tries+1))
        if [ "$tries" -ge 100 ]; then
            echo "Timed out waiting for $*" >&2
            tail -20 "$work"/*.log >&2
            exit 1
        fi
        sleep 0.1
    done
}
weston --backend=x11-backend.so --socket="$WAYLAND_DISPLAY" \
    --width=1400 --height=900 --idle-time=0 >"$work/weston.log" 2>&1 &
compositor=$!
wait_for test -S "$work/$WAYLAND_DISPLAY"
WAYLAND_DEBUG=client DISPLAY= "out/DenseNotes-$(uname -m).AppImage" \
    --appimage-extract-and-run >"$work/client.log" 2>&1 &
app=$!
wait_for grep -Fq 'set_app_id("app.densenotes")' "$work/client.log"
wait_for grep -Eq 'wl_surface(#|@)[0-9]+\.attach\(wl_buffer' "$work/client.log"
desktop-file-validate "$XDG_DATA_HOME/applications/app.densenotes.desktop"
cmp packages/icons/logo.svg "$XDG_DATA_HOME/icons/hicolor/scalable/apps/app.densenotes.svg"

# Allow compositing and the shell's startup fade to finish.
sleep 1
root=$(xdotool search --onlyvisible --name '.*' | head -1)
xdotool windowfocus "$root" mousemove --window "$root" 670 450
sleep 0.3
xdotool key ctrl+n
sleep 0.3
xdotool type "Trip"
xdotool key Return
printf '%s' '<p><font color="red"><b>Lake</b></font></p>' \
    '<ul><li><input type="checkbox" checked>Pack lunch</li></ul>' \
    | wl-copy --type text/html 2>"$work/clipboard.log"
sleep 0.4
xdotool key ctrl+v
wait_for grep -rFq -- '- [x] Pack lunch' "$DENSE_NOTES_HOME/notes"
grep -hF '**Lake**' "$DENSE_NOTES_HOME"/notes/*.md
if grep -q 'color=' "$DENSE_NOTES_HOME"/notes/*.md; then exit 1; fi
echo "Wayland identity, icon, keyboard entry and rich paste passed"
