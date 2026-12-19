package gcpolicy

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

func availableMemory() uint64 {
	value, err := syscall.Sysctl("hw.memsize")
	if err != nil {
		return 0
	}

	// Sysctl drops a trailing zero byte, which the high byte of the 64-bit value always is.
	var buf [unsafe.Sizeof(uint64(0))]byte
	copy(buf[:], value)

	return binary.LittleEndian.Uint64(buf[:])
}
