//go:build unix

package readfile

import (
	"errors"
	"os"
	"syscall"
)

// File returns the text of the file at path. It makes the system calls itself: os.File also registers
// every file with the network poller, which takes five more calls and is of no use for regular files.
func File(path string) ([]byte, error) {
	fd, err := retry(func() (int, error) { return syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0) })
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}

	defer syscall.Close(fd)

	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return nil, &os.PathError{Op: "stat", Path: path, Err: err}
	}

	size := int(stat.Size)
	text := buffer(size)

	// Files that do not tell their size, such as those in /proc, say 0: read them to the end.
	for size == 0 || len(text) < size {
		if len(text) == cap(text) {
			text = append(text, 0)[:len(text)]
		}

		n, err := retry(func() (int, error) { return syscall.Read(fd, text[len(text):cap(text)]) })
		if err != nil {
			Free(text)
			return nil, &os.PathError{Op: "read", Path: path, Err: err}
		}

		if n == 0 {
			break
		}

		text = text[:len(text)+n]
	}

	return text, nil
}

func retry(call func() (int, error)) (int, error) {
	for {
		n, err := call()
		if !errors.Is(err, syscall.EINTR) {
			return n, err
		}
	}
}
