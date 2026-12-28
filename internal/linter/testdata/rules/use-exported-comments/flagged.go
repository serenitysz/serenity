package sample

// want 21 `exported constant "First" has no comment; say what it is for`
// want 27 `exported variable "Fourth" has no comment; say what it is for`
// want 30 `exported variable "Fifth" has no comment; say what it is for`

type Store struct{} // want `exported type "Store" has no comment; say what it is for`

func New() *Store { return nil } // want `exported function "New" has no comment; say what it is for`

func (s *Store) Get() {} // want `exported method "Store.Get" has no comment; say what it is for`

type (
	One struct{} // want `exported type "One" has no comment; say what it is for`

	Two struct{} // want `exported type "Two" has no comment; say what it is for`
)

const (
	zero = iota
	First
	Second
	// Third has one.
	Third
)

var Fourth = 1

//go:generate stringer
var Fifth = 2

//go:noinline
func Fast() {} // want `exported function "Fast" has no comment; say what it is for`

// Deprecated: use New.
func Old() {} // want `exported function "Old" has no comment; say what it is for`

type List []int // want `exported type "List" has no comment; say what it is for`

func (l List) Len() int { return len(l) } // want `exported method "List.Len" has no comment; say what it is for`

func (l List) Swap(i, j int) {} // want `exported method "List.Swap" has no comment; say what it is for`
