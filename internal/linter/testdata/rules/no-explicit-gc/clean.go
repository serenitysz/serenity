package sample

import (
	"runtime"
	"runtime/debug"
)

type collector struct{}

func (collector) GC() {}

func others(runtime collector) {
	runtime.GC()
}

func settings() {
	debug.SetGCPercent(50)
	runtime.Gosched()
}
