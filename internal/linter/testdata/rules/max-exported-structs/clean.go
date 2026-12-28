package sample

type A struct{}

type B struct{}

type (
	C        struct{ D struct{ E struct{} } }
	D[T any] struct{ items []T }
)

type E = struct{}

// The others are not exported, or not structs.
type (
	f      struct{}
	_f     struct{}
	été    struct{}
	日本     struct{}
	_      struct{}
	G      interface{ Get() struct{} }
	H      []struct{ Name string }
	I      map[string]struct{}
	J      func() struct{}
	K      A
	L      = B
	M      *struct{}
	Number int
)

// Nobody else can use a type of a function.
func local() any {
	type Local struct{}
	type Other struct{}

	return struct{ a Local }{}
}

var Value struct{ Name string }
