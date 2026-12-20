package secret

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	allocateVM = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtAllocateVirtualMemory")
	kernel     = windows.NewLazySystemDLL("kernel32.dll")
	register   = kernel.NewProc("WerRegisterExcludedMemoryBlock")
	unregister = kernel.NewProc("WerUnregisterExcludedMemoryBlock")
)

type memory struct {
	data                     []byte
	addr                     uintptr
	locked, hidden, excluded bool
}

func allocate(n int) *memory {
	if n > 0 && allocateVM.Find() == nil {
		// Receive the native address as a pointer, never reconstruct a Go
		// pointer from a saved integer. Windows rounds size up to a page.
		var base *byte
		size := uintptr(n)
		status, _, _ := allocateVM.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&base)),
			0, uintptr(unsafe.Pointer(&size)), windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
		if status == 0 {
			p := uintptr(unsafe.Pointer(base))
			m := &memory{addr: p, data: unsafe.Slice(base, n)}
			m.locked = windows.VirtualLock(p, uintptr(n)) == nil
			if uint64(n) <= 1<<32-1 && register.Find() == nil && unregister.Find() == nil {
				status, _, _ := register.Call(p, uintptr(n))
				m.excluded = status == 0
			}
			return m
		}
	}
	return &memory{data: make([]byte, n)}
}

func (m *memory) protect(mode uint32) bool {
	var prev uint32
	return windows.VirtualProtect(m.addr, uintptr(len(m.data)), mode, &prev) == nil
}

func (m *memory) hide() {
	m.hidden = m.addr != 0 && m.protect(windows.PAGE_NOACCESS)
}

func (m *memory) show() bool {
	if m.hidden && !m.protect(windows.PAGE_READWRITE) {
		return false
	}
	m.hidden = false
	return true
}

func (m *memory) release() {
	if m.show() {
		clear(m.data)
	}
	if m.excluded {
		unregister.Call(m.addr)
	}
	if m.locked {
		_ = windows.VirtualUnlock(m.addr, uintptr(len(m.data)))
	}
	if m.addr != 0 {
		_ = windows.VirtualFree(m.addr, 0, windows.MEM_RELEASE)
	}
	m.data = nil
}
