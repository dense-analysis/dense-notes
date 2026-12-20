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
    # The AppImage runtime waits for its AppRun child. Stop the child first
    # so Fyne can flush preferences before we remove the test directory.
    if [ -n "${app:-}" ]; then
        pkill -TERM -P "$app" || kill "$app" 2>/dev/null || true
        wait "$app" 2>/dev/null || true
    fi
    if [ -n "${compositor:-}" ]; then
        kill "$compositor" 2>/dev/null || true
        wait "$compositor" 2>/dev/null || true
    fi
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
# Check the actual AppImage against the system EGL implementation. Only
# this test process loads the forwarding library from the private directory.
cc -shared -fPIC packaging/testdata/wayland-egl.c -ldl -lEGL \
    -o "$work/libwayland-egl.so.1"
TMPDIR="$work" WAYLAND_DEBUG=client DISPLAY='' LD_LIBRARY_PATH="$work" \
    "out/DenseNotes-$(uname -m).AppImage" \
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
xdotool type "dense-fixture-42"
xdotool key Return
xdotool type "dense-fixture-42"
xdotool key Return
wait_for test -s "$DENSE_NOTES_HOME/notes/2e965580-4b54-4c25-97d6-bb7c12dd36ba.md"
sleep 0.6

# Resize the illustrated welcome note using Weston's corner drag. Keep
# the pointer inside the window so this also works without decorations.
start=$(wc -l <"$work/client.log")
xdotool mousemove 1100 680 sleep 0.1 keydown Super_L mousedown 3 sleep 0.1
for step in $(seq 1 20) $(seq 19 -1 0); do
    xdotool mousemove "$((1100 - 10*step))" "$((680 - 7*step))" sleep 0.02
done
xdotool mouseup 3 keyup Super_L
sleep 0.5
tail -n "+$((start+1))" "$work/client.log" >"$work/drag.log"
if ! grep -q 'EGL resize current' "$work/drag.log" ||
    grep -q 'EGL resize detached' "$work/drag.log"; then
    echo "Wayland must keep the EGL surface current during a drag" >&2
    exit 1
fi
# In this 1x software session the EGL buffer must match GLFW's current
# opaque region. Ignore tiny cursor and decoration surfaces.
awk -F '[(),]' '
    function size(w, h) {
        if (w > 300 && h > 300) return sprintf("%dx%d", w, h)
    }
    /wl_region.*\.add\(0, 0,/ && size($4, $5) {
        want = size($4, $5)
    }
    /wl_shm_pool.*\.create_buffer\(/ {
        sub(/^new id /, "", $2)
        buffer[$2] = size($4, $5)
    }
    /\.attach\(wl_buffer/ && buffer[$2] {
        if (buffer[$2] != want) {
            print "Stale Wayland buffer", buffer[$2], "expected", want
            exit 1
        }
        seen[want] = 1
    }
    END {
        if (length(seen) < 3) {
            print "Did not observe a Wayland resize"
            exit 1
        }
    }
' "$work/client.log"
echo "Wayland resize passed"

xdotool key ctrl+n
sleep 0.3
xdotool type "Trip"
xdotool key Return
printf '%s' '<p><font color="red"><b>Lake</b></font></p>' \
    '<ul><li><input type="checkbox" checked>Pack lunch</li></ul>' \
    | wl-copy --type text/html 2>"$work/clipboard.log"
sleep 0.4
xdotool key ctrl+v
DENSE_TEST_WAYLAND="$DENSE_NOTES_HOME" go test -count=1 -run '^TestWaylandPaste$' ./packages/notebook

# Requesting HTML from a text-only owner can temporarily take focus on
# Wayland. Ensure the original text is still pasted. Replace the clipboard
# before copying it back so a no-op paste and copy cannot pass together.
xdotool key ctrl+n
sleep 0.4
xdotool type "Diagram"
xdotool key Return
sleep 0.4
xdotool key ctrl+e
sleep 0.4
printf '%s\n%s\n%s\n%s' '```mermaid' 'flowchart LR' 'A --> B' '```' >"$work/source"
wl-copy --type text/plain <"$work/source" 2>>"$work/clipboard.log"
sleep 0.4
xdotool key ctrl+v
sleep 1
printf 'clipboard replaced' | wl-copy --type text/plain 2>>"$work/clipboard.log"
sleep 0.4
xdotool key ctrl+a
sleep 0.3
xdotool key ctrl+c
sleep 0.5
timeout 4 wl-paste --no-newline --type 'text/plain;charset=utf-8' >"$work/copied"
cmp "$work/source" "$work/copied"
echo "Wayland identity, icon, setup, encrypted save, rich paste and Markdown copy passed"
