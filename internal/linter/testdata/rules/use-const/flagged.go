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

// A named type that is not an interface can be the type of a constant.
var base level = 2 // want `replace variable "base" with a constant`

func typed() (level, float64) {
	var ratio float64 = 2 // want `replace variable "ratio" with a constant in function "typed"`

	return base, ratio
}
