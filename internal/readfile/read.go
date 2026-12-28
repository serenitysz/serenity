// Package readfile reads whole files with as few system calls as it can, into the memory of files that
// nobody needs any more.
package readfile

import (
	"math/bits"
	"sync"
	"unsafe"
)

// minSize is the least memory that a text gets. Smaller ones would take as much to keep as to make.
const minSize = 512

// free has the memory that Free got back, by the exponent of its size, which is a power of two.
var free [bits.UintSize]sync.Pool

// Free lets other files have the memory of text, which nothing may use from now on. Only its last user
// can tell, so a text that is not freed is fine: the garbage collector takes it.
func Free(text []byte) {
	if size := uint(cap(text)); size >= minSize && size&(size-1) == 0 {
		free[bits.TrailingZeros(size)].Put(unsafe.SliceData(text))
	}
}

// buffer returns empty memory for size bytes.
func buffer(size int) []byte {
	exponent := bits.Len(uint(max(size, minSize)) - 1)

	if start, ok := free[exponent].Get().(*byte); ok {
		return unsafe.Slice(start, 1<<exponent)[:0]
	}

	return make([]byte, 0, 1<<exponent)
}
