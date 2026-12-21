package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestWaylandResizeTrace(t *testing.T) {
	// libdecor's GTK plugin attaches a 1228x808 shadow before the first
	// 1180x760 app frame. Later it can also reuse an opaque region's ID.
	const trace = `[12.300] {Default Queue} -> wl_region#30.add(0, 0, 1180, 760)
wl_surface#29.set_opaque_region(wl_region#30)
wl_region#30.destroy()
wl_shm_pool#32.create_buffer(new id wl_buffer#33, 0, 1180, 760, 4720, 0)
xdg_wm_base#20.get_xdg_surface(new id xdg_surface#19, wl_surface#29)
xdg_surface#19.get_toplevel(new id xdg_toplevel#34)
wl_subcompositor#21.get_subsurface(new id wl_subsurface#36, wl_surface#35, wl_surface#29)
wl_shm_pool#37.create_buffer(new id wl_buffer#38, 0, 1228, 808, 4912, 0)
wl_surface#35.attach(wl_buffer#38, 0, 0)
xdg_toplevel#34.set_app_id("app.densenotes")
wl_region#30.add(0, 0, 1228, 845)
wl_surface#35.set_opaque_region(wl_region#30)
wl_surface#35.attach(wl_buffer#38, 0, 0)
[13.500] {mesa egl surface queue} -> wl_surface#29.attach(wl_buffer#33, 0, 0)
wl_region#49.add(0, 0, 1170, 753)
wl_surface#29.set_opaque_region(wl_region#49)
wl_shm_pool#52.create_buffer(new id wl_buffer#53, 0, 1170, 753, 4680, 0)
wl_surface#29.attach(wl_buffer#53, 0, 0)
wl_region#54.add(0, 0, 1160, 746)
wl_surface#29.set_opaque_region(wl_region#54)
wl_shm_pool#55.create_buffer(new id wl_buffer#56, 0, 1160, 746, 4640, 0)
wl_surface#29.attach(wl_buffer#56, 0, 0)
`
	for _, tc := range []struct {
		name, input, start, failure string
	}{
		{"decorated", trace, "0", ""},
		{"legacy IDs", strings.ReplaceAll(trace, "#", "@"), "0", ""},
		{"no drag", trace, "999", "Did not observe a Wayland resize"},
		{"early stale", strings.Replace(trace, "attach(wl_buffer#53", "attach(wl_buffer#33", 1), "0",
			"Stale Wayland buffer 1180x760 expected 1170x753 on wl_surface#29"},
		{"missing buffer", trace + "wl_surface#29.attach(wl_buffer#98, 0, 0)", "0",
			"Missing Wayland dimensions for wl_surface#29 or wl_buffer#98"},
		{"stale", trace + "wl_surface#29.attach(wl_buffer#53, 0, 0)", "0",
			"Stale Wayland buffer 1170x753 expected 1160x746 on wl_surface#29"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("awk", "-v", "start="+tc.start, "-f", "../testdata/wayland-resize.awk")
			cmd.Stdin = strings.NewReader(tc.input)
			out, err := cmd.CombinedOutput()
			if (err != nil) != (tc.failure != "") || strings.TrimSpace(string(out)) != tc.failure {
				t.Fatalf("unexpected result: %v, %s", err, out)
			}
		})
	}
}
