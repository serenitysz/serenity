package sample

var retries = 3 // want `replace variable "retries" with a constant`

// Another file changes counter, so only prefix can be a constant.
var counter, prefix = 0, "job-" // want `replace variable "prefix" with a constant`

func label(name string) string {
	var sep = ": " // want `replace variable "sep" with a constant in function "label"`

	return prefix + name + sep
}

func shadowed() int {
	var limit = 10 // want `replace variable "limit" with a constant in function "shadowed"`

	for range retries {
		limit := 0
		limit++
	}

	return limit
}
