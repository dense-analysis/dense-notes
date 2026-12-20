//go:build linux || darwin

package secret

import "golang.org/x/sys/unix"

// Keep secrets off shared Go heap pages. Locking and dump restrictions
// are best effort under OS resource limits and sandbox policies.
type memory struct {
	data                   []byte
	mapped, locked, hidden bool
}

func allocate(n int) *memory {
	if n > 0 {
		b, err := unix.Mmap(-1, 0, n, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
		if err == nil {
			exclude(b)
			return &memory{data: b, mapped: true, locked: unix.Mlock(b) == nil}
		}
	}
	return &memory{data: make([]byte, n)}
}

func (m *memory) hide() {
	m.hidden = m.mapped && unix.Mprotect(m.data, unix.PROT_NONE) == nil
}

func (m *memory) show() bool {
	if m.hidden && unix.Mprotect(m.data, unix.PROT_READ|unix.PROT_WRITE) != nil {
		return false
	}
	m.hidden = false
	return true
}

func (m *memory) release() {
	if m.show() {
		clear(m.data)
	}
	if m.locked {
		_ = unix.Munlock(m.data)
	}
	if m.mapped {
		_ = unix.Munmap(m.data)
	}
	m.data = nil
}
