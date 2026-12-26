//go:build !unix

package readfile

import "os"

// Into reads the file at path. It does not use buf here.
func Into(_ []byte, path string) ([]byte, error) {
	return os.ReadFile(path)
}
