package secret

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsMemoryProtection(t *testing.T) {
	s := FromString("synthetic secret")
	defer s.Destroy()
	mem := s.state.mem
	check := func(want uint32) {
		t.Helper()
		var info windows.MemoryBasicInformation
		if mem.addr == 0 {
			t.Fatal("no dedicated memory region")
		}
		if err := windows.VirtualQuery(mem.addr, &info, unsafe.Sizeof(info)); err != nil {
			t.Fatal(err)
		}
		if info.Protect != want {
			t.Fatalf("page protection %x, want %x", info.Protect, want)
		}
	}
	check(windows.PAGE_NOACCESS)
	if err := s.WithBytes(func([]byte) error { check(windows.PAGE_READWRITE); return nil }); err != nil {
		t.Fatal(err)
	}
	check(windows.PAGE_NOACCESS)
}
