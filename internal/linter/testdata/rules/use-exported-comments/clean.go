package sample

// Client talks to a server.
type Client struct{}

// Open opens it.
func (c *Client) Open() {}

func (c *Client) Error() string { return "" }

func (c *Client) String() string { return "" }

func (c *Client) Unwrap() error { return nil }

func (c *Client) Read(p []byte) (int, error) { return 0, nil }

func (c *Client) Write(p []byte) (int, error) { return 0, nil }

func (c *Client) close() {}

type client struct{}

func (c client) Open() {}

/* Block is documented in another way. */
type Block struct{}

// The sizes of the shirts.
type (
	Small  struct{}
	Medium struct{}
)

// Sizes, from the lowest one.
const (
	S = iota
	M
)

const (
	A = 1 // the first letter
	B = 2 // the second one
)

const (
	hidden = 1
	other  = 2
)

// Both are for the tests.
var Left, Right int

type byAge []Client

func (b byAge) Len() int           { return len(b) }
func (b byAge) Less(i, j int) bool { return false }
func (b byAge) Swap(i, j int)      {}

// ByName sorts clients.
type ByName []Client

func (b ByName) Len() int           { return len(b) }
func (b ByName) Less(i, j int) bool { return false }
func (b ByName) Swap(i, j int)      {}

// Getter gets.
type Getter interface {
	Get()
}

func local() {
	type Local struct{}
	const Limit = 1
}
