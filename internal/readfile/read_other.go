//go:build !unix

package readfile

import (
	"bytes"
	"os"
)

// File returns the text of the file at path.
func File(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}

	// It wants room to spare to find the end of the file.
	text := bytes.NewBuffer(buffer(int(info.Size()) + bytes.MinRead))
	_, err = text.ReadFrom(file)

	return text.Bytes(), err
}
