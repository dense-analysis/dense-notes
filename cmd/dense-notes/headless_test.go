//go:build ci

package main

import (
	"os"
	"testing"
)

// TestDesktopRoundTrip can launch this test binary on a host without
// accelerated OpenGL. Fyne's in-memory ShowAndRun returns immediately,
// so keep the client alive until the parent test ends the subprocess.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--password-stdin" {
		main()
		select {}
	}
	os.Exit(m.Run())
}
