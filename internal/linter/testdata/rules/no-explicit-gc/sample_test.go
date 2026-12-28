package sample

import (
	"runtime"
	"testing"
)

func TestLeak(t *testing.T) {
	runtime.GC()
}
