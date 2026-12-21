package mobile

import (
	"bytes"
	"errors"
	"io"
	"os"

	"dense.notes/packages/notebook"
	"golang.org/x/sys/unix"
)

func ImportPrompt() string { return notebook.ImportPrompt }

// Android's document provider retains ownership of its file descriptor.
// The same Linux implementation is exercised by the host bridge tests.
type ImportProgress interface {
	Progress(done, total int64)
}

func (c *Client) ImportPlaintext(fd int64, progress ImportProgress) (string, error) {
	if fd < 0 || fd > 1<<31-1 {
		return "", errors.New("invalid ZIP descriptor")
	}
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return "", err
	}
	file := os.NewFile(uintptr(dup), "import.zip")
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	var src io.ReaderAt = file
	size := info.Size()
	if !info.Mode().IsRegular() || size == 0 {
		// Some providers return only a pipe. ZIP needs random access to
		// the directory at the end. Never cache plaintext on the device.
		const limit = 64 << 20
		data, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil {
			return "", err
		}
		defer clear(data)
		if len(data) > limit {
			return "", errors.New("save this large ZIP to Downloads and choose it there")
		}
		src, size = bytes.NewReader(data), int64(len(data))
	}
	result, err := c.book.ImportPlaintext(src, size, func(done, total int) {
		if progress != nil {
			progress.Progress(int64(done), int64(total))
		}
	})
	if err != nil {
		return "", err
	}
	return result.String(), nil
}
