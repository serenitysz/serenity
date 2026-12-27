package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// replace writes data as the new content of exe, a program that may be running. exe has the old
// content until the new one is on the disk, so an error at any point leaves it working.
func replace(exe string, data []byte) error {
	info, err := os.Stat(exe)
	if err != nil {
		return fmt.Errorf("could not read the current binary: %w", err)
	}

	// In the same directory, since a file cannot be renamed to another disk.
	next, err := os.CreateTemp(filepath.Dir(exe), ".serenity-*")
	if err != nil {
		return fmt.Errorf("could not write next to the current binary: %w", err)
	}
	defer os.Remove(next.Name()) // nothing is left to remove once it is renamed

	_, err = next.Write(data)
	if err = errors.Join(err, next.Chmod(info.Mode().Perm()), next.Sync(), next.Close()); err != nil {
		return fmt.Errorf("could not write the new binary: %w", err)
	}

	if err := swap(next.Name(), exe); err != nil {
		return fmt.Errorf("could not replace the current binary: %w", err)
	}

	return nil
}

func swap(next, exe string) error {
	if runtime.GOOS != "windows" {
		return os.Rename(next, exe)
	}

	// Windows does not replace or remove a program that runs, but it can rename one. The old one
	// stays until the next update.
	old := exe + ".old"
	_ = os.Remove(old)

	if err := os.Rename(exe, old); err != nil {
		return err // @serenity-ignore error-not-wrapped: the error names the files; replace adds the context
	}

	if err := os.Rename(next, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}

	return nil
}
