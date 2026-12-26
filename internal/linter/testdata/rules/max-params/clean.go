package sample

func none() {}

func five(a, b int, c string, d, e bool) {}

// The receiver and type parameters do not count.
func (c *client) method(a, b, d, e, f int) {}

func generic[A, B any](a A, b B, c, d, e int) {}

// Function literals are not checked.
var literal = func(a, b, c, d, e, f int) {}
