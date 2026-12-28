package other

import (
	"errors"
	"fmt"
	"testing"
)

type client struct {
	on    bool
	level int
	names []string
}

func noBody(strict bool)

func empty(strict bool) {}

func unused(strict bool) { fmt.Println("no flag") }

// These turn a bool into something else.
func toInt(b bool) int {
	if b {
		return 1
	}

	return 0
}

func toText(b bool) string {
	if b {
		return "yes"
	} else {
		return "no"
	}
}

func write(b bool) {
	if b {
		fmt.Println("true")
	} else {
		fmt.Println("false")
	}
}

// The bool is a value that these set.
func (c *client) setOn(on bool) { c.on = on }

func (c *client) setLevel(high bool) {
	if high {
		c.level = 10
		return
	}

	c.level = 1
	fmt.Println(c.level)
}

func (c *client) SetNames(on bool) {
	if on {
		c.names = []string{"a"}
		c.on = true
	} else {
		c.names = nil
		c.on = false
	}
}

func setAll(clients []*client, on bool) {
	if on {
		for _, c := range clients {
			c.on = true
		}
	} else {
		for _, c := range clients {
			c.on = false
		}
	}
}

// One way is a check, or does nothing.
func queue(name string, missing bool) bool {
	if missing {
		if debug {
			fmt.Println("missing:", name)
		}

		return true
	}

	for range name {
		fmt.Println(name)
	}

	return false
}

func helper(t *testing.T, err error, wantErr bool) {
	t.Helper()

	if wantErr {
		if err == nil {
			t.Fatal("no error")
		}

		return
	}

	if err != nil {
		t.Fatal(err)
	}
}

func validate(name string, required bool) error {
	if required {
		if name == "" {
			return errors.New("no name")
		}

		if len(name) > 5 {
			return errors.New("long name")
		}

		return nil
	}

	fmt.Println("optional")
	fmt.Println(name)

	return nil
}

func assert(ok bool, message string) {
	if !ok {
		fmt.Println("failed")
		panic(message)
	}
}

func list(names []string, recursive bool) ([]string, error) {
	if recursive {
		return nil, errors.New("not supported")
	}

	for i := range names {
		names[i] += "/"
	}

	return names, nil
}

func enabled(name string, on bool) {
	if !on {
		return
	}

	fmt.Println(name)
	fmt.Println("done")
}

func log(name string, verbose bool) error {
	if verbose {
		fmt.Println(name)
		fmt.Println("done")
	}

	return nil
}

// Both ways share code.
func shared(names []string, sorted bool) []string {
	if sorted {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}

	return names
}

func falls(names []string, sorted bool) {
	if sorted {
		fmt.Println("a")
		fmt.Println("b")
	}

	fmt.Println(names)
	fmt.Println(names)
}

func workBefore(names []string, sorted bool) {
	total := 0
	for _, name := range names {
		total += len(name)
	}

	if sorted {
		fmt.Println("a", total)
		fmt.Println("b", total)
	} else {
		fmt.Println("c", total)
		fmt.Println("d", total)
	}
}

func twoBefore(names []string, sorted bool) {
	total := len(names)
	first := names[0]

	if sorted {
		fmt.Println("a", total)
		fmt.Println("b", first)
	} else {
		fmt.Println("c", total)
		fmt.Println("d", first)
	}
}

// Something else decides too.
func more(n int, strict bool) {
	if strict && n > 0 {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

func initialized(n int, strict bool) {
	if m := n * n; strict {
		fmt.Println("a", m)
		fmt.Println("b")
	} else {
		fmt.Println("c", m)
		fmt.Println("d")
	}
}

func assigned(n int, strict bool) {
	strict = strict || n > 0

	if strict {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

// The condition is not a parameter, or not one of the type bool.
var debug bool

func global(n int) {
	if debug {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

type mode bool

func named(n int, m mode) {
	if m {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

func pointer(n int, strict *bool) {
	if *strict {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

func field(c client) {
	if c.on {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

func (on boolean) receiver() {
	if on {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

type boolean bool

func local(n int) {
	strict := n > 0

	if strict {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

func received(done chan bool) {
	if <-done {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

// What calls a function literal says what it gets.
var literal = func(strict bool) {
	if strict {
		fmt.Println("a")
		fmt.Println("b")
	} else {
		fmt.Println("c")
		fmt.Println("d")
	}
}

func deep(t *testing.T, strict bool) {
	t.Run("a", func(t *testing.T) {
		if strict {
			fmt.Println("a")
			fmt.Println("b")
		} else {
			fmt.Println("c")
			fmt.Println("d")
		}
	})
}
