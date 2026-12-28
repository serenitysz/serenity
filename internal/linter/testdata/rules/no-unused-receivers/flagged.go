package sample

import "errors"

type client struct {
	name string
	next *client
}

type set[T comparable] struct{ all map[T]struct{} }

type pair[K comparable, V any] struct{}

type number int

func (c client) timeout() int { return 5 } // want `receiver "c" is not used; leave out its name`

func (c *client) kind() string { // want `receiver "c" is not used; leave out its name`
	return "client"
}

func (s *set[T]) max() int { return 10 } // want `receiver "s" is not used; leave out its name`

func (p pair[K, V]) zero() (key K, value V) { return key, value } // want `receiver "p" is not used; leave out its name`

func (n number) empty() {} // want `receiver "n" is not used; leave out its name`

func (client client) sameName() string { return "x" } // want `receiver "client" is not used; leave out its name`

func (число *client) letters() int { return 1 } // want `receiver "число" is not used; leave out its name`

func (c *client) parens() int { return 1 } // want `receiver "c" is not used; leave out its name`

func (c client /* a copy */) after() int { return 1 } // want `receiver "c" is not used; leave out its name`

func (c /* a copy */ client) between() int { return 1 } // want `receiver "c" is not used; leave out its name`

func (
	c *client, // want `receiver "c" is not used; leave out its name`
) onItsLine() int {
	return 1
}

// Other things with the name of the receiver do not use it.
func (c *client) hidden(list []int) int { // want `receiver "c" is not used; leave out its name`
	for _, c := range list {
		println(c)
	}

	total := func(c int) int { return c }(1)

	{
		c := 2
		total += c
	}

	return total
}

type box struct{ name client }

func (name *client) names(b box) box { // want `receiver "name" is not used; leave out its name`
	println(b.name.kind())

name:
	for {
		break name
	}

	return box{name: client{}}
}

func (c *client) inMyFunction() func() { // want `receiver "c" is not used; leave out its name`
	return func() { println("no receiver") }
}

func (c *client) failed() error { // want `receiver "c" is not used; leave out its name`
	println("failed")
	return errors.New("failed")
}

func (c *client) panics() { // want `receiver "c" is not used; leave out its name`
	println("no")
	panic("no")
}

// The name gets another value first. Without the receiver, it would have the type of that, so there is no fix.
func (c *client) replaced(other *client) *client { // want `receiver "c" is not used; leave out its name`
	c, err := other, error(nil)
	if err != nil {
		return nil
	}

	return c
}
