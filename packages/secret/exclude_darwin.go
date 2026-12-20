package secret

import "golang.org/x/sys/unix"

func exclude(b []byte) {
	// Ask XNU to also zero pages that are still wired on process exit.
	_ = unix.Madvise(b, unix.MADV_ZERO_WIRED_PAGES)
}
