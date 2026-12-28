package sample

import (
	"os"
	"testing"
)

var folder = os.TempDir()

func TestMain(m *testing.M) {
	prepare()

	// The tests need the folder.
	code := m.Run()
	os.RemoveAll(folder)
	// The code of the tests.
	os.Exit(code) // want `remove os.Exit: the test program exits with the result of m.Run by itself`
}

func prepare() {}
