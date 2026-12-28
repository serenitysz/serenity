package sample

type Undocumented struct{}

// says nothing of its name
type Store interface {
	Get() // want `exported interface method "Store.Get" has no comment; say what it is for`
	// Set sets.
	Set()
	// Drops it.
	Drop() // want `comment on exported interface method "Store.Drop" should start with its name`
	close()
}

type memory struct{}

func (memory) Get() {} // want `exported method "memory.Get" has no comment; say what it is for`

// says nothing of its name
func (memory) Set() {}

func (memory) String() string { return "" }

// @serenity-ignore no-magic-numbers: a comment for a tool says nothing
func Ignored() int { return 42 } // want `exported function "Ignored" has no comment; say what it is for`

// @serenity-ignore no-magic-numbers: the first line that says something counts
// Size returns how large it is.
func Size() int { return 42 }
