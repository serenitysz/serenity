//go:build go1.21

package sample

func old() *int {
	n := 3
	return &n // new takes a value only since Go 1.26, and the file asks for an older one
}
