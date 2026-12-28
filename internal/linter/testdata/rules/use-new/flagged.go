package sample

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type options struct {
	name    *string
	timeout *time.Duration
	limit   *int64
	size    *int
	seen    *time.Time
	next    []*options
	any     any
}

type kind string

type list[T any] struct{ first *T }

const most = 10

// Where a value is kept.

func assign(o *options, all []string, names map[string]*string) []*string {
	timeout := 30 * time.Second
	o.timeout = &timeout // want `use new(30 * time.Second) instead of timeout, which is only there for its address`

	name := "main" // a comment about the name
	o.name = &name // want `use new("main") instead of name, which is only there for its address`

	// This one stays above.
	upper := strings.ToUpper(all[0])
	names["upper"] = &upper // want `use new(strings.ToUpper(all[0])) instead of upper, which is only there for its address`

	first := all[0]
	// Between the two.
	names["first"] = &first // want `use new(all[0]) instead of first, which is only there for its address`

	last := all[len(all)-1]

	pointers := append([]*string{}, &last) // want `use new(all[len(all)-1]) instead of last, which is only there for its address`

	copied := *o
	o.next[0] = &copied // want `use new(*o) instead of copied, which is only there for its address`

	other := *o.next[0]
	o = &other // want `use new(*o.next[0]) instead of other, which is only there for its address`

	count := 0
	counter := &count // want `use new(0) instead of count, which is only there for its address`
	*counter++

	isLong := (len(all) > most)
	var long = &isLong // want `use new(len(all) > most) instead of isLong, which is only there for its address`
	_ = long

	return pointers
}

func typed(o *options, size int, id kind) {
	var limit int64 = 42
	o.limit = &limit // want `use new(int64(42)) instead of limit, which is only there for its address`

	var length int = size
	o.size = &length // want `use new(size) instead of length, which is only there for its address`

	var half int = most / 2
	o.size = &half // want `use new(most / 2) instead of half, which is only there for its address`

	var plain = size
	o.size = &plain // want `use new(size) instead of plain, which is only there for its address`

	var second time.Duration = 1000
	o.timeout = &second // want `use new(time.Duration(1000)) instead of second, which is only there for its address`

	var hidden any = false
	o.any = &hidden // want `use new(any(false)) instead of hidden, which is only there for its address`

	var word kind = "word"
	o.any = []*kind{&word} // want `use new(kind("word")) instead of word, which is only there for its address`

	converted := string(id)
	o.name = &converted // want `use new(string(id)) instead of converted, which is only there for its address`

	minutes := 5
	var rest int
	o.size = &minutes // want `use new(5) instead of minutes, which is only there for its address`
	rest++
}

func returned(size *int, text string) (*int, *string, error) {
	n := *size
	s := text
	return &n, &s, nil // want `use new(*size) instead of n, which is only there for its address` `use new(text) instead of s, which is only there for its address`
}

func literals(ctx context.Context, size int, all chan *options) *options {
	name := "a"
	limit := int64(size)

	first := &options{
		name:  &name,  // want `use new("a") instead of name, which is only there for its address`
		limit: &limit, // want `use new(int64(size)) instead of limit, which is only there for its address`
		size:  new(3),
	}

	size2 := 3
	all <- &options{size: &size2} // want `use new(3) instead of size2, which is only there for its address`

	sent := *first
	all <- &sent // want `use new(*first) instead of sent, which is only there for its address`

	age := 3
	go start(ctx, options{size: &age}) // want `use new(3) instead of age, which is only there for its address`

	deferred := 4
	defer start(ctx, options{size: &deferred}) // want `use new(4) instead of deferred, which is only there for its address`

	return first
}

// Where a call has to stay before another one.

func calls(o *options, all chan string) {
	now := time.Now()
	o.seen = &now // want `use new(time.Now()) instead of now, which is only there for its address`

	text := fmt.Sprintf("%d-%s", *o.size, *o.name)
	o.name = &text // want `use new(fmt.Sprintf("%d-%s", *o.size, *o.name)) instead of text, which is only there for its address`

	received := <-all
	o.name = &received // want `use new(<-all) instead of received, which is only there for its address`

	size := *o.size
	o.next[index()] = &options{size: &size} // want `use new(*o.size) instead of size, which is only there for its address`

	name := "a literal is the same everywhere"
	o.next[index()] = &options{name: &name} // want `use new("a literal is the same everywhere") instead of name, which is only there for its address`

	before := *o.size
	after := index()
	*o = options{any: []*int{&before, &after}} // want `use new(*o.size) instead of before, which is only there for its address` `use new(index()) instead of after, which is only there for its address`
}

func clauses(o *options, i int, all chan int) {
	switch i {
	case 1:
		one := i
		o.size = &one // want `use new(i) instead of one, which is only there for its address`
	default:
		if limit := int64(i); limit > 0 {
			inner := limit
			o.limit = &inner // want `use new(limit) instead of inner, which is only there for its address`
		}
	}

	select {
	case got := <-all:
		half := got / 2
		o.size = &half // want `use new(got / 2) instead of half, which is only there for its address`
	}

	for range i {
		func() *int { n := i; return &n }() // want `use new(i) instead of n, which is only there for its address`
	}
}

// A name that is something else in other places.

func otherNames(o *options) *options {
	name := "a"
	o.name = &name // want `use new("a") instead of name, which is only there for its address`
	fmt.Println(o.name, options{name: nil})

	size := 1
	return &options{size: &size} // want `use new(1) instead of size, which is only there for its address`
}

func (l *list[T]) set(value T) {
	kept := value
	l.first = &kept // want `use new(value) instead of kept, which is only there for its address`
}

// Functions that do the same.

func ptr[T any](v T) *T { return &v } // want `use new(v) instead of ptr, which only returns the address of its parameter`

func newInt64(v int64) *int64 { // want `use new(v) instead of newInt64, which only returns the address of its parameter`
	return &v
}

func Exported(at time.Time) *time.Time { return &at }

func cast(i int) *uint64 {
	big := uint64(i)
	return &big // want `use new(uint64(i)) instead of big, which is only there for its address`
}

func local() []*string {
	str := func(s string) *string { return &s } // want `use new(s) instead of str, which only returns the address of its parameter`
	return []*string{str("a"), str("b")}
}

func start(context.Context, options) {}
func index() int                     { return 0 }
