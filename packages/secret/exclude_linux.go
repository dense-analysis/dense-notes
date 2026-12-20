package secret

import "golang.org/x/sys/unix"

func exclude(b []byte) {
	_ = unix.Madvise(b, unix.MADV_DONTDUMP)
	if unix.Madvise(b, unix.MADV_WIPEONFORK) != nil {
		_ = unix.Madvise(b, unix.MADV_DONTFORK)
	}
}
