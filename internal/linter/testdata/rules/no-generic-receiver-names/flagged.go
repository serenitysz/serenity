package sample

type Client struct{ name string }

func (this *Client) Name() string { return this.name } // want `receiver name "this" says nothing of its type; use a letter or two of "Client"`

func (self Client) Copy() Client { return self } // want `receiver name "self" says nothing of its type; use a letter or two of "Client"`

func (_ Client) Kind() string { return "client" } // want `receiver name "_" is not needed; leave it out`

func (_ *Client) Close() {} // want `receiver name "_" is not needed; leave it out`

// want `receiver name "_" is not needed; leave it out`
func (_ /* unused */ *Client) Open() {}

type list[T any] []T

func (this list[T]) len() int { return len(this) } // want `receiver name "this" says nothing of its type; use a letter or two of "list"`

func (_ list[_]) kind() string { return "list" } // want `receiver name "_" is not needed; leave it out`
