//go:build go1.26 && linux

package sample

func lines() *int {
	n := 3
	return &n // want `use new(3) instead of n, which is only there for its address`
}
