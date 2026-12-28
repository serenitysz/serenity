package sample

import "fmt"

type (
	value    interface{}                   // want `use any instead of interface{}`
	alias    = interface{}                 // want `use any instead of interface{}`
	values   []interface{}                 // want `use any instead of interface{}`
	fixed    [2]interface{}                // want `use any instead of interface{}`
	byName   map[string]interface{}        // want `use any instead of interface{}`
	byKey    map[interface{}]interface{}   // want `use any instead of interface{}` `use any instead of interface{}`
	pointer  *interface{}                  // want `use any instead of interface{}`
	parens   (interface{})                 // want `use any instead of interface{}`
	both     chan interface{}              // want `use any instead of interface{}`
	receives <-chan interface{}            // want `use any instead of interface{}`
	convert  func(interface{}) interface{} // want `use any instead of interface{}` `use any instead of interface{}`
)

type holder[T interface{}, U comparable] struct { // want `use any instead of interface{}`
	first      T                                     // the usual one
	rest, more interface{}                           // want `use any instead of interface{}`
	last       func(name string, all ...interface{}) // want `use any instead of interface{}`
}

type described interface {
	interface{} // want `use any instead of interface{}`
	fmt.Stringer
	Describe(as interface{}) interface{} // want `use any instead of interface{}` `use any instead of interface{}`
}

var (
	none  interface{}                               // want `use any instead of interface{}`
	list  = []interface{}{1, "a", interface{}(nil)} // want `use any instead of interface{}` `use any instead of interface{}`
	boxed = holder[interface{}, int]{}              // want `use any instead of interface{}`
)

// want 38 `use any instead of interface{}`
var written interface {
}

const size = len([1]interface{}{}) // want `use any instead of interface{}`

func (h *holder[T, U]) set(v interface{}) { // want `use any instead of interface{}`
	h.rest = v
}

func first[T interface{}](all []T) T { return all[0] } // want `use any instead of interface{}`

func external(all ...interface{}) (one interface{}, err error) // want `use any instead of interface{}` `use any instead of interface{}`

func use(v interface{}) string { // want `use any instead of interface{}`
	any := fmt.Sprint(v)
	other, ok := v.(interface{ String() string })

	switch v := v.(type) {
	case nil, fmt.Stringer:
		return any
	case []interface{}:
		return fmt.Sprint(v...)
	}

	if ok {
		return other.String()
	}

	return any
}

func inside(v any) {
	switch v.(type) {
	case fmt.Stringer:
	case interface{}: // want `use any instead of interface{}`
	}

	_ = first([]interface{}{v}) // want `use any instead of interface{}`
	_ = first[interface{}](nil) // want `use any instead of interface{}`
	_ = v.(interface{})         // want `use any instead of interface{}`
	_ = func(v interface{}) {   // want `use any instead of interface{}`
		var data map[string]interface{} // want `use any instead of interface{}`
		_ = data
	}

	for range make(chan interface{}) { // want `use any instead of interface{}`
		type local interface{} // want `use any instead of interface{}`
	}

	/* before */
	var _ interface{} /* after */ // want `use any instead of interface{}`
}
