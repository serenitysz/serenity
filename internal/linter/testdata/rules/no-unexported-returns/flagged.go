package sample

import "context"

type client struct{}

type Pool struct{}

type key[T any] struct{}

func New() *client { return nil } // want `"New" is exported, but returns "client", a type that its callers cannot name`

func All() []client { return nil } // want `"All" is exported, but returns "client", a type that its callers cannot name`

func (p *Pool) Get(ctx context.Context) (*client, error) { return nil, nil } // want `"Get" is exported, but returns "client", a type that its callers cannot name`

func (p *Pool) Counts() (n int, by map[client]int) { return 0, nil } // want `"Counts" is exported, but returns "client", a type that its callers cannot name`

func Named() map[string][]*client { return nil } // want `"Named" is exported, but returns "client", a type that its callers cannot name`

func Next() <-chan client { return nil } // want `"Next" is exported, but returns "client", a type that its callers cannot name`

func Key() key[int] { return key[int]{} } // want `"Key" is exported, but returns "key", a type that its callers cannot name`

func Two() (a, b client) { return a, b } // want `"Two" is exported, but returns "client", a type that its callers cannot name`

type clients = []client

func Clients() clients { return nil } // want `"Clients" is exported, but returns "clients", a type that its callers cannot name`
