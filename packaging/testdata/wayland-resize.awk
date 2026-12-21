# libdecor can attach buffers larger than the window to its subsurfaces.
# Follow the app ID back to the wl_surface that owns the content instead.
BEGIN { FS = "[.(), ]+" }
{
    # Ignore timestamps and optional queue names. Keep the full object
    # identifiers so both wl_surface@19 and wl_surface#19 traces work.
    sub(/^.*->[[:space:]]*/, "")
    sub(/\(new id /, "(")
}
$2 == "get_xdg_surface" { surface[$3] = $4 }
$2 == "get_toplevel" { toplevel[$3] = surface[$1] }
$2 == "set_app_id" && /"app\.densenotes"/ { app = toplevel[$1] }

# GLFW sets a single opaque rectangle over the content at 1x scale.
# Regions can be destroyed and their IDs reused before the next frame.
$1 ~ /^wl_region/ && $2 == "add" && $3 == 0 && $4 == 0 {
    region[$1] = $5 "x" $6
}
$2 == "set_opaque_region" { want[$1] = region[$3] }
$2 == "create_buffer" { buffer[$3] = $5 "x" $6 }
$2 == "destroy" { delete region[$1]; delete buffer[$1] }

$1 == app && $2 == "attach" && $3 ~ /^wl_buffer/ {
    if (!want[app] || !buffer[$3]) {
        fail("Missing Wayland dimensions for " app " or " $3)
    }
    if (buffer[$3] != want[app]) {
        fail("Stale Wayland buffer " buffer[$3] " expected " want[app] " on " app)
    }
    if (NR > start) seen[want[app]] = 1
}
function fail(message) {
    print message
    failed = 1
    exit 1
}
END {
    if (failed) exit 1
    if (!app) fail("Did not find the Dense Notes Wayland surface")
    if (length(seen) < 3) fail("Did not observe a Wayland resize")
}
