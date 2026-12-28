package sample

import (
	"os"
	"testing"
)

var dir = os.TempDir()

func TestMain(m *testing.M) {
	setup()

	// The tests need the folder.
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code) // want `remove os.Exit: the test program exits with the result of m.Run by itself`
}

func setup() {}
