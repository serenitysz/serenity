package sample

import "unsafe"

func low(p unsafe.Pointer) {
	println("the runtime and what fmt needs cannot import it", p)
}
