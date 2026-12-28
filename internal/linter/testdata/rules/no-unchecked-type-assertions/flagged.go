package sample

import "io"

func name(v any) string {
	return v.(string) // want `this panics when the value is not of type string; use v, ok := x.(T)`
}

func more(v any, list []any) {
	s := v.(string)              // want `this panics when the value is not of type string; use v, ok := x.(T)`
	n, _ := v.(int)              // want `when the value is not of type int, this goes on with a zero value; check the second one`
	var _, _ = v.(int)           // want `when the value is not of type int, this goes on with a zero value; check the second one`
	println(s, n, list[0].(int)) // want `this panics when the value is not of type int; use v, ok := x.(T)`

	v.(io.Closer).Close() // want `this panics when the value is not of type io.Closer; use v, ok := x.(T)`

	a, b := v.(int), v.(string) // want `this panics when the value is not of type int; use v, ok := x.(T)` `this panics when the value is not of type string; use v, ok := x.(T)`
	println(a, b)

	if v.(bool) { // want `this panics when the value is not of type bool; use v, ok := x.(T)`
		println("yes")
	}

	switch v.(int) { // want `this panics when the value is not of type int; use v, ok := x.(T)`
	case 1:
	}

	switch v.(type) {
	case int, string:
		println(v.(bool)) // want `this panics when the value is not of type bool; use v, ok := x.(T)`
	}

	if _, ok := v.(int); !ok {
		println(v.(string)) // want `this panics when the value is not of type string; use v, ok := x.(T)`
	}

	if _, ok := v.(int); !ok {
		println(v.(int)) // want `this panics when the value is not of type int; use v, ok := x.(T)`
	}

	if _, ok := v.(int); ok {
		println("yes")
	} else {
		println(v.(int)) // want `this panics when the value is not of type int; use v, ok := x.(T)`
	}
}

// Nothing says that these hold.
func goesOn(v, w any) {
	if _, ok := v.(int); !ok {
		println("not an int")
	}

	println(v.(int)) // want `this panics when the value is not of type int; use v, ok := x.(T)`

	if n, ok := w.(int); ok && n > 1 {
		return
	}

	println(w.(int)) // want `this panics when the value is not of type int; use v, ok := x.(T)`

	_, isBool := v.(bool)
	if _, ok := w.(bool); !ok {
		return
	}

	println(isBool, v.(bool)) // want `this panics when the value is not of type bool; use v, ok := x.(T)`
}
