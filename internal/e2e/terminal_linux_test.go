package e2e

import (
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func init() { newTerminal = linuxTerminal }

func linuxTerminal() (screen *os.File, printed func() string, err error) {
	behind, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}

	var number, unlocked uint32

	for request, value := range map[uintptr]*uint32{syscall.TIOCSPTLCK: &unlocked, syscall.TIOCGPTN: &number} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, behind.Fd(), request, uintptr(unsafe.Pointer(value))); errno != 0 {
			return nil, nil, errno
		}
	}

	screen, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}

	text := make(chan string, 1)

	// A terminal only holds a few kilobytes, so something has to read them.
	go func() {
		data, _ := io.ReadAll(behind) // the end of a terminal is an error
		text <- strings.ReplaceAll(string(data), "\r\n", "\n")

		behind.Close()
	}()

	return screen, func() string { return <-text }, nil
}
