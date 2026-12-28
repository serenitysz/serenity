//go:build !linux && !darwin

package readfile

import "os"

// HasChangeTime reports whether stamps have the time of the last change, and so tell every one.
const HasChangeTime = false

// Stat returns the stamp of the file at path.
func Stat(path string) (Stamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Stamp{}, err
	}

	return Stamp{Size: info.Size(), ModTime: info.ModTime().UnixNano()}, nil
}
