//go:build linux || darwin

package readfile

import (
	"os"
	"syscall"
)

// HasChangeTime reports whether stamps have the time of the last change, and so tell every one.
const HasChangeTime = true

// Stat returns the stamp of the file at path.
func Stat(path string) (Stamp, error) {
	var stat syscall.Stat_t

	_, err := retry(func() (int, error) { return 0, syscall.Stat(path, &stat) })
	if err != nil {
		return Stamp{}, &os.PathError{Op: "stat", Path: path, Err: err}
	}

	modified, changed := times(&stat)

	return Stamp{
		Size:       stat.Size,
		ModTime:    modified.Nano(),
		ChangeTime: changed.Nano(),
		Device:     uint64(stat.Dev),
		Inode:      uint64(stat.Ino),
	}, nil
}
