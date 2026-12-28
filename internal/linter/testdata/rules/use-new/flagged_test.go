package sample

import "time"

// Only this package can call it, whatever its name.
func PointerTo(at time.Time) *time.Time { return &at } // want `use new(at) instead of PointerTo, which only returns the address of its parameter`
