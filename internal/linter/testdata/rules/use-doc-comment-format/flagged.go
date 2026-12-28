package sample

// want 22 `comment on exported variable "Limit" should start with its name`
// want 27 `comment on exported constant "Max" should start with its name`

// Keeps the items.
type Store struct{} // want `comment on exported type "Store" should start with its name`

// The Stores of an app.
type StoreList struct{} // want `comment on exported type "StoreList" should start with its name`

// Creates a store.
func New() *Store { return nil } // want `comment on exported function "New" should start with its name`

// GetAll the items.
func (s *Store) Get() {} // want `comment on exported method "Store.Get" should start with its name`

/* returns the items */
func (s *Store) Items() {} // want `comment on exported method "Store.Items" should start with its name`

// limit of the items.
var Limit = 1

const (
	min = 1
	// The highest one.
	Max = 2
)

type (
	// Has nothing.
	Empty struct{} // want `comment on exported type "Empty" should start with its name`
)

// open opens it.
//
// Open was called open before.
func Open() {} // want `comment on exported function "Open" should start with its name`
