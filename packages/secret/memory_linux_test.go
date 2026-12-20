package secret

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unsafe"
)

func TestLinuxMemoryProtection(t *testing.T) {
	s := FromString("synthetic secret")
	defer s.Destroy()
	m := s.state.mem
	if !m.mapped || !m.hidden {
		t.Fatal("expected inaccessible private mapping at rest")
	}
	addr := uintptr(unsafe.Pointer(&m.data[0]))
	check := func(readable bool) {
		t.Helper()
		info, err := os.ReadFile("/proc/self/smaps")
		if err != nil {
			t.Skip("smaps unavailable")
		}
		inside := false
		for line := range strings.SplitSeq(string(info), "\n") {
			if inside && strings.HasPrefix(line, "VmFlags:") {
				fields := " " + line + " "
				if !strings.Contains(fields, " dd ") || (!strings.Contains(fields, " wf ") && !strings.Contains(fields, " dc ")) ||
					m.locked && !strings.Contains(fields, " lo ") {
					t.Fatal("missing mapping protection", line)
				}
				return
			}
			if inside || !strings.Contains(line, "-") {
				continue
			}
			var begin, end uintptr
			var perms string
			if n, _ := fmt.Sscanf(line, "%x-%x %s", &begin, &end, &perms); n == 3 && begin <= addr && addr < end {
				want := "---p"
				if readable {
					want = "rw-p"
				}
				if perms != want {
					t.Fatalf("mapping permissions %s, want %s", perms, want)
				}
				inside = true
			}
		}
		t.Fatal("mapping not found")
	}
	check(false)
	if err := s.WithBytes(func([]byte) error { check(true); return nil }); err != nil {
		t.Fatal(err)
	}
	check(false)
}
