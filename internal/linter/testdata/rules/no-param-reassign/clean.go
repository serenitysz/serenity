package other

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const limit = 10

type options struct {
	name  string
	limit int
}

type node struct {
	next *node
	err  error
}

// Defaults.
func defaults(n int, name string, o *options, w io.Writer) (int, string, *options, io.Writer) {
	if n == 0 {
		n = limit
	}

	if name == "" {
		name = "default"
	} else if len(name) > limit {
		name = "long"
	}

	switch {
	case o == nil:
		o = &options{}
	}

	if w == nil {
		w = os.Stderr
	}

	return n, name, o, w
}

func afterCheck(o *options, name string) *options {
	if o != nil {
		return o
	}

	switch name {
	case "":
		return nil
	}

	o = &options{}
	name = "default"
	println(name)

	return o
}

func negative(n int, on bool) int {
	if on {
		n = 1
	}

	if n < 0 {
		return 0
	}

	n = 5

	return n
}

// Values that come from the parameter.
func derived(b []byte, n int, name string, ctx context.Context) error {
	name = strings.TrimSpace(name)
	b = b[1:]
	b = append(b, name...)
	n += 2
	n++
	n = n * 2

	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	<-ctx.Done()

	return ctx.Err()
}

func throughOthers(path string, w io.Writer, list []int) error {
	clean, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}

	path = clean
	println(path)

	buffer := bufio.NewWriter(w)
	w = buffer

	longer := make([]int, 2*len(list))
	copy(longer, list)
	list = longer
	println(len(list))

	return nil
}

func walk(n *node) *node {
	for n != nil {
		next := n.next
		n = next
	}

	return n
}

func unwrap(err error) error {
	switch e := err.(type) {
	case *os.PathError:
		err = e.Err
	}

	return err
}

// One error after the other.
func errs(name string, err error) error {
	if err != nil {
		return err
	}

	file, err := os.Open(name)
	if err != nil {
		return err
	}

	err = file.Close()

	return err
}

func joined(err error) error {
	println(err.Error())

	err = errors.New("last")

	return err
}

// Two names change places.
func swap(a, b int) (int, int) {
	a, b = b, a
	return a, b
}

func swapInTwo(a, b int) (int, int) {
	old := a
	a = b
	b = old

	return a, b
}

// The value of the caller is gone already.
func counted(n, skip int, b []byte) int {
	for n > 5 {
		n--
	}

	for b[skip] == ' ' {
		skip++
	}

	println(skip)

	n = limit
	skip = 0

	return n + skip
}

func ranged(i int, list []int) int {
	println(i)

	for i = range list {
		println(i)
	}

	i = 0

	return i
}

func (o *options) stored(name string) string {
	o.name = strings.ToLower(name)
	name = o.name

	return name
}

// They depend on something.
func inBlocks(n int, on bool) int {
	println(n)

	if on {
		n = 1
	}

	for range 2 {
		n = 2
	}

	{
		n = 3
	}

	switch on {
	case true:
		n = 4
	}

	return n
}

func jumps(state int) int {
	println(state)

again:
	state = 1

	if state == 0 {
		goto again
	}

	return state
}

func released(b []byte) {
	println(len(b))

	b = nil

	time.Sleep(time.Second)
}

// Something keeps the variable.
func closure(done bool) {
	defer func() { println(done) }()

	done = true
}

func address(n int) *int {
	p := &n
	n = 5

	return p
}

func wraps(next func() int) func() int {
	println(next())

	inner := next
	next = func() int { return inner() + 1 }

	return next
}

// No parameter.
var global int

func results(name string) (n int, err error) {
	n = 5
	err = errors.New(name)
	global = 3

	local := 1
	local = 2

	return n + local, err
}

func (o options) receiver() string {
	o = options{}
	return o.name
}

func fields(o options, list []int, p *int) {
	o.name = "a"
	list[0] = 1
	*p = 2

	println(o.name)
}

func shadowed(n int) {
	println(n)

	{
		n := 5
		println(n)
	}

	_ = func(n int) { println(n) }

	if n := 3; n > 2 {
		return
	}
}

func blank(_ int) {
	_ = 5
}

func types(kind any) {
	type t = int

	switch kind := kind.(type) {
	case t:
		kind = 5
		println(kind)
	}
}
