package sample

import (
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()
	syscall.Exit(code) // want `remove syscall.Exit: the test program exits with the result of m.Run by itself`
}
