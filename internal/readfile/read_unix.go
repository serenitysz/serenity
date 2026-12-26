//go:build unix

package readfile

import (
	"errors"
	"os"
	"syscall"
)

// Into reads the file at path into buf, growing it when it is too small. It makes the system
// calls itself: os.File also registers every file with the network poller, which takes five
// more calls and is of no use for regular files.
func Into(buf []byte, path string) ([]byte, error) {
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
	if cap(buf) < size || buf == nil {
		buf = make([]byte, 0, size)
	}

	buf = buf[:0]

	// Files that do not tell their size, such as those in /proc, say 0: read them to the end.
	for size == 0 || len(buf) < size {
		if len(buf) == cap(buf) {
			buf = append(buf, 0)[:len(buf)]
		}

		n, err := retry(func() (int, error) { return syscall.Read(fd, buf[len(buf):cap(buf)]) })
		if err != nil {
			return nil, &os.PathError{Op: "read", Path: path, Err: err}
		}

		if n == 0 {
			break
		}

		buf = buf[:len(buf)+n]
	}

	return buf, nil
}

func retry(call func() (int, error)) (int, error) {
	for {
		n, err := call()
		if !errors.Is(err, syscall.EINTR) {
			return n, err
		}
	}
}
