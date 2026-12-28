package sample

import (
	"runtime"
	rt "runtime"
)

func handle() {
	runtime.GC()  // want `runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so`
	defer rt.GC() // want `runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so`
}
