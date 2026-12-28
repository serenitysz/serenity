package update

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// replace writes data as the new content of exe, a program that may be running. exe has the old
// content until the new one is on the disk, so an error at any point leaves it working.
func replace(exe string, data []byte) error {
	info, err := os.Stat(exe)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: the errors of this file name the operation and the path
	}

	// In the same directory, since a file cannot be renamed to another disk.
	next, err := os.CreateTemp(filepath.Dir(exe), ".serenity-*")
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: see above
	}
	defer os.Remove(next.Name()) // nothing is left to remove once it is renamed

	_, err = next.Write(data)
	if err = errors.Join(err, next.Chmod(info.Mode().Perm()), next.Sync(), next.Close()); err != nil {
		return err
	}

	if runtime.GOOS != "windows" {
		return os.Rename(next.Name(), exe)
	}

	// Windows does not replace or remove a program that runs, but it can rename one. The old one
	// stays until the next update.
	old := exe + ".old"
	_ = os.Remove(old)

	if err := rename(exe, old); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: see above
	}

	if err := rename(next.Name(), exe); err != nil {
		return errors.Join(err, rename(old, exe))
	}

	return nil
}

// rename renames a file of Windows, where that fails for the moment in which something else reads the file. It
// gives up after about a second.
func rename(from, to string) (err error) {
	for wait := time.Millisecond; wait <= time.Second; wait += wait {
		if err = os.Rename(from, to); err == nil {
			break
		}

		time.Sleep(wait)
	}

	return err // @serenity-ignore no-unwrapped-errors: see above
}
