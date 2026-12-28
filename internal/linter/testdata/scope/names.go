// Package sample has names that are hard to follow, for the test that compares scope with the type checker.
package sample

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	. "sort"
	str "strings"
	"sync"
	"time"
)

type (
	str2   string
	int8   string
	number int
	alias  = number
	fn     func(a, b string) (int, error)
	getter func() fn
	guard  struct{ sync.Mutex }
	outer  struct {
		guard
		*inner
		next  *outer
		calls map[string]func() bool
		list  []func() string
		at    [3]time.Time
		each  fn
	}
	inner struct {
		name string
		do   func() (string, bool)
	}
	named interface {
		Name() string
		io.Reader
	}
	wide interface {
		named
		Close() error
		get(n int) (wide, bool)
	}
	pair[K comparable, V any] struct {
		key K
		val V
	}
	list[T any] []T
	node        struct{ left, right *node }
	rec         []rec
)

var (
	pkg      = 1
	made     = make(map[string][]int, 3)
	variable = func(s string) (n int, err error) { return len(s), nil }
	table    = map[string]func(int) string{"a": func(int) string { return "" }}
	one, two = both()
	anon     struct {
		x, y int
		in   struct{ z string }
	}
	byName  = str.ToUpper
	zero    alias
	literal = pair[string, int]{"a", 1}
	ptr     = &literal
	shift   = 1 << pkg
	_, last = variable("x")
)

const (
	first = iota
	second
	word         = "w"
	size         = len(word)
	typed  int64 = 3
	letter       = 'x'
	ratio        = 1 / 2.0
)

func both() (int, string)                       { return 1, "" }
func (o *outer) Name() string                   { return o.name }
func (o outer) self() *outer                    { return &o }
func (i *inner) hidden() (first inner, ok bool) { return *i, true }
func (p pair[K, V]) Key() K                     { return p.key }
func (l list[T]) at(i int) T                    { return l[i] }
func generic[T any, L ~[]T](in L) (T, L)        { return in[0], in }
func variadic(format string, args ...any) []any { return args }
func param(f func() (string, error), g fn, in wide, time guard) {
	a, err := f()
	b, _ := g(a, a)
	c, ok := in.get(b)
	d := in.Name()
	time.Lock()
	_, _, _, _, _, _ = a, err, b, c, ok, d
	f2 := in.Name
	e := f2()
	_ = e
	name := (*outer).Name
	h := name(nil)
	_ = h
	self := outer.self
	i := self(outer{}).next.self()
	_ = i
}

func shadows(len func(string) string, string bool, nil error) {
	a := len("x")
	b := string
	c := nil
	_, _, _ = a, b, c
	true := 1
	d := true
	_ = d
	type int float64
	var e int = 3
	f := e
	g := int(3)
	_, _ = f, g
	fmt := "x"
	h := fmt
	_ = h
	{
		make := func(n number) (alias, error) { return n, nil }
		i, j := make(3)
		_, _ = i, j
	}
	k := make([]int, 3)
	l := k[0]
	_, _ = k, l
	append := variadic
	m := append("x")
	_ = m
}

func flows(ch <-chan pair[string, bool], out chan<- error, m map[number][]str2, o *outer, any interface{ m() string }) (res struct{ ok bool }) {
	v, ok := <-ch
	w := <-ch
	x := w.key
	y, z := m[1]
	a := m[2][0]
	b := o.at[1]
	c := b.Add(time.Second)
	d := time.Now()
	e := time.Since(d)
	f := e / 2
	g := o.calls["x"]()
	h := o.list[0]()
	i, j := o.do()
	k := o.guard
	l := o.next.next.inner
	n := any.m()
	p := *l
	q := p.name
	r := rand.IntN(3)
	s := str.Fields("a b")[0]
	t := errors.New("x")
	u := &p
	aa := (*u).name + "x"
	ab := -r
	ac := !ok
	ad := aa == s
	ae := [...]string{"a"}
	af := ae[0]
	ag := []byte(aa)
	ah := ag[0]
	ai := aa[0]
	aj := aa[1:]
	ak := ae[:]
	al := number(3)
	am := (alias)(al)
	an := (*inner)(u)
	ao, ap := o.hidden()
	aq := generic[int, []int]
	ar, as := aq(nil)
	at, au := generic([]string{})
	av := func() (int, string) { return 1, "" }
	aw, ax := av()
	ay := func() time.Duration { return 1 }()
	az := ptr.Key()
	ba := list[bool]{true}.at(0)
	bb := IntSlice{1}
	bc := bb[0]
	bd := Reverse(bb)
	be := byName("x")
	bf := table["a"](1)
	bg := anon.in.z
	bh := variable
	bi, bj := bh("x")
	bk := fmt.Sprint
	bl := bk("x")
	bm := node{}.left.right
	bn := rec{}[0][0]
	bo := shift + 1
	bp := complex(1, 2)
	bq := real(bp)
	br := min(1, 2.0)
	bs := cap(ak)
	bt := new(time.Time)
	bu := *bt
	bv := res.ok
	bw := func(ok string) string { return ok }(aa)
	_, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ = v, x, y, z, a, c, f, g, h, i, j, k, n, q, t, ab, ac
	_, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ = ad, af, ah, ai, aj, am, an, ao, ap, ar, as, at, au, aw, ax, ay, az
	_, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ = ba, bc, bd, be, bf, bg, bi, bj, bl, bm, bn, bo, bq, br, bs, bu, bv
	_ = bw
	return
}

func blocks(v any, in named, items []pair[string, int], ch chan string) (err error) {
	switch x := v.(type) {
	case int:
		a := x
		_ = a
	case string, error:
		b := x
		_ = b
	case func() string:
		c := x()
		_ = c
	case *outer:
		d := x.name
		x, e := x.next, x
		_, _, _ = d, e, x
	default:
		x, y := "a", x
		_, _ = x, y
	}

	for i, item := range items {
		a, b := i, item.key
		i := item
		c := i
		_, _, _ = a, b, c
	}

	for i := range 3 {
		a := i
		_ = a
	}

	for i, r := range "abc" {
		a, b := i, r
		_, _ = a, b
	}

	for k := range made {
		a := k
		_ = a
	}

	for s := range ch {
		a := s
		_ = a
	}

	for x := range func(yield func(string) bool) {} {
		a := x
		_ = a
	}

	if err := in.(io.Closer).Close(); err != nil {
		a := err
		_ = a
	} else if x, err := variable("x"); err != nil {
		a, b := x, err
		_, _ = a, b
	}

	select {
	case s := <-ch:
		a := s
		_ = a
	case s, ok := <-ch:
		a, b := s, ok
		_, _ = a, b
	}

	if x, ok := v.(interface{ m() (int, bool) }); ok {
		a, b := x.m()
		_, _ = a, b
	}

	type outer struct{ name int }
	var o outer
	a := o.name
	b := outer{}.name
	c := (&outer{}).name
	_, _, _ = a, b, c

	number := func(x int) string { return "" }
	d := number(3)
	_ = d

	var f, g = both()
	var h, i string
	const j, k = 1, "x"
	l := k
	n := j
	_, _, _, _, _, _ = f, g, h, i, l, n

loop:
	for {
		break loop
	}

	return
}

func types2[T any, N ~int | ~float64, F func() T, P interface {
	*T
	Set(string)
}](t T, n N, f F, p P, ns []N) {
	a := t
	b := n
	c := f()
	d := *p
	e := ns[0]
	g := n * 2
	h := -n
	i := N(3)
	var j T
	k := []T{t}[0]
	l := any(t)
	m := func() T { return t }()
	_, _, _, _, _, _, _, _, _, _, _, _ = a, b, c, d, e, g, h, i, j, k, l, m
}
