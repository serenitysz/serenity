package sample

import "time"

type config struct {
	name   string
	server struct { // want `the struct in field "server" has no name; declare a type for it`
		host string
		port int
	}

	tls *struct { // want `the struct in field "tls" has no name; declare a type for it`
		cert string
	}

	routes []struct { // want `the struct in field "routes" has no name; declare a type for it`
		path string
	} `json:"routes"`

	grid [3][4]struct { // want `the struct in field "grid" has no name; declare a type for it`
		x, y int
	}

	users map[string]struct { // want `the struct in field "users" has no name; declare a type for it`
		id int
	}

	keys map[struct{ x, y int }]string // want `the struct in field "keys" has no name; declare a type for it`

	done chan struct{ err error } // want `the struct in field "done" has no name; declare a type for it`

	parens (struct{ a int }) // want `the struct in field "parens" has no name; declare a type for it`

	min, max struct{ value int } // want `the struct in field "min" has no name; declare a type for it`

	Exported struct { // want `the struct in field "Exported" has no name; declare a type for it`
		// Each of the levels needs a name.
		Inner struct { // want `the struct in field "Inner" has no name; declare a type for it`
			Last []*struct { // want `the struct in field "Last" has no name; declare a type for it`
				Value int
			}
		}
	}

	/* before */
	commented/* between */ struct { // want `the struct in field "commented" has no name; declare a type for it`
		a int
	} // after
}

type (
	box[T any] struct {
		item struct{ value T } // want `the struct in field "item" has no name; declare a type for it`
	}

	byName map[string]struct {
		settings struct{ timeout time.Duration } // want `the struct in field "settings" has no name; declare a type for it`
	}

	alias = struct {
		a struct{ b int } // want `the struct in field "a" has no name; declare a type for it`
	}

	точка struct {
		имя struct{ a int } // want `the struct in field "имя" has no name; declare a type for it`
	}
)

func local() any {
	type answer struct {
		data struct{ id int } // want `the struct in field "data" has no name; declare a type for it`
	}

	return answer{}
}
