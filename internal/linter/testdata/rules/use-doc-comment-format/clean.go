package sample

// Client talks to a server.
type Client struct{}

// A Server answers.
type Server struct{}

// An Item is in a store.
type Item struct{}

// The Pool has clients.
type Pool struct{}

// This Thing is another one.
type Thing struct{}

//go:noinline

// Close, when it is open, closes it.
//
//go:noinline
func (c *Client) Close() {}

/*
Send sends.
*/
func (c *Client) Send() {}

// Size is how large it is.
const Size = 42

// Deprecated: use Client.
type Old struct{}

func Undocumented() {}

// says what it wants
func hidden() {}

// The sizes.
const (
	Small = iota
	// biggest
	Large
)

// Some types.
type (
	One struct{}
	Two struct{}
)

const (
	A = 1 // the first letter
)

type client struct{}

// opens it
func (client) Open() {}

// prints it
func (c *Client) String() string { return "" }

// Run
func Run() {}
