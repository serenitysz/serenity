package sample

import (
	"io"
	"runtime"
	rt "runtime"
	"runtime/pprof"
)

func handle() {
	runtime.GC()  // want `runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so`
	defer rt.GC() // want `runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so`
}

// The profile is of what was there before.
func late(w io.Writer) error {
	if err := pprof.WriteHeapProfile(w); err != nil {
		return err
	}

	runtime.GC() // want `runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so`

	return nil
}

func inside(w io.Writer) error {
	func() {
		runtime.GC() // want `runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so`
	}()

	return nil
}
