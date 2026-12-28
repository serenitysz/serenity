package linter

import (
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"strconv"
	"sync"
	"testing"

	"github.com/serenitysz/serenity/internal/typetest"
)

// oddForms is syntax that people rarely write, and that rules forget. Not all of it means something to the
// compiler, but a linter gets to see it while someone types.
const oddForms = `package sample

import ()
import _ "embed"
import (. "strings"; other "fmt"; "C")

const ()
var ()
type ()

func empty() () {}
func () receiver() {}
func (T) unnamed(int, ...string) (_, _ error) { return }
func (*(T)) parens(a, b (int), c ...(int)) (x (int)) { return (a) }
func (t *Pair[K, _]) generic() (K, error)
func outside[P any, Q interface{ ~int | ~string; String() string }, R *P | []Q,](p P, q ...Q) (r R)
func (a, b T) two() {}
func (r struct{ a int }) change() { r.a, r.b.c = 1, 2; r.a++ }
func (r []T) change() { r[0].a = 1; r = nil; *r = nil }

type (
	T = struct { int; *U; io.Reader; a, b, _ int "tag"; c struct{}; Pair[int, string]; *other.State }
	Pair[K comparable, V any] struct { K K; V V }
	U interface { error; ~[]byte | map[string]int; m(int) (string, error); *T }
	F func(func(int) func(), ...interface{}) (<-chan chan<- int, chan (<-chan int))
	A [len("abc") + 1][...]int
	S []struct{}
	N [N]N
	G Pair[Pair[int, []int], func()]
)

const a, b = iota, 1 << iota
const (
	c = 'x' + 0x1p-2i
	d
	_, e = 1_000, 0b1
)

var x, y = f()
var _ = [...]string{2: "a", "b", 0: ""}
var _, _ int = (((1))), -+^!<-*&x
var z = []map[string][]*T{{"a": {{}, {a: 1}, nil}}, nil, 0: {}}
var _ = struct{ a int }{1}.a + (func() int { return 1 })() + [1]int{}[0] + (*T).m(nil) + interface{ m() }.m(nil)
var _ = map[T]func(){{}: func() {}, {a: 1}: nil}
var _, _ = x.(T).y.([]int)[1:2:3][:][0:][:1], x[a, b][c](d...)
var s = "" + ` + "``" + ` + "\x00\n" + '\'' + "%w %d%%"

func _() {}
func _() {}
func init() { ; }

func statements() {
	;;
	{}
	{ { ; } }
	var a, b int; const c = 1; type t struct{}
	a, b = b, a
	a.b.c, d[0], *e, (f) = 1, 2, 3, 4
	a += 1; a &^= 2; a <<= 3; a++; (a)--; *a.b--
	x, _ := f()
	_ = x
	f(); (f)(); f()(); (func() {})(); func() { recover() }()
	<-ch; <-(<-ch)
	ch <- <-ch
	go f(); go func() {}(); defer (f)(x...); defer func() { defer recover() }()
	return
}

func branches() (a int, _ error) {
	if x {}
	if x := 1; x == 1 {} else if ; y {} else {}
	if (func() bool { return true })() { return 1, nil } else { goto L }
	switch {}
	switch x := f(); {}
	switch x := f(); (x) { case 1, 2, "a": ; case nil: fallthrough; default: ; }
	switch f() { default: break; case <-ch: }
	switch x.(type) {}
	switch x := y.(type) { case nil: case int, *T, []func(): _ = x; default: }
	switch z := 1; x := (y).(type) { case error: _, _ = x, z }
	select {}
	select { case <-ch: ; case x = <-ch: ; case x, ok := <-ch: ; case ch <- 1: break; default: }
	for {}
	for x {}
	for ;; {}
	for ; x; {}
	for i := 0; i < 1; i++ { continue }
	for i, j := 0, 1; ; i, j = j, i { break }
	for range x {}
	for range 10 {}
	for i := range 10 { _ = i }
	for a[0], b.c = range x {}
	for _, _ = range func(func(int, int) bool) {} {}
	for k, v := range map[string]int{} { _, _ = k, v }
L:
	for { break L }
M: N: { goto M }
	goto N
O: P:
}

func ends() int { panic(1); }
func (T) Error() string { return T{}.Error() }
func last() { L: }
`

// piece is a part of a file that another one of its kind can take the place of. What comes out is often code.
type piece struct {
	kind       string
	start, end int
}

func piecesOf(src string) (all []piece) {
	file := parseSource(src)

	ast.Inspect(file, func(n ast.Node) bool {
		kind := ""

		switch n := n.(type) {
		case nil, *ast.File, *ast.FieldList:
			return n != nil
		case *ast.GenDecl:
			if n.Tok == token.IMPORT {
				return false
			}

			kind = "declaration"
		case ast.Decl:
			kind = "declaration"
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause, ast.Spec, *ast.Field:
			kind = fmt.Sprintf("%T", n)
		case ast.Stmt:
			kind = "statement"
		case ast.Expr:
			kind = "expression"
		}

		start, end := int(n.Pos()-file.FileStart), int(n.End()-file.FileStart)
		if start < end && end <= len(src) {
			all = append(all, piece{kind, start, end})
		}

		return true
	})

	return all
}

func parseSource(src string) *ast.File {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}

	return file
}

// mixer writes new code from pieces of the golden files: a new rule gets code that is about its words as soon
// as it has a golden folder, in places that nobody thought of.
type mixer struct {
	files  choices
	pieces map[string]choices // by kind
}

// choices are texts to choose from, with a number for each one.
type choices map[string]uint64

// pick returns one of the texts. Another number gives another one, and more texts change few of the answers: a
// new golden file does not make all of the random code new.
func (c choices) pick(number uint64) (picked string) {
	least := uint64(math.MaxUint64)

	for text, own := range c {
		// The finalizer of SplitMix64.
		x := own ^ number
		x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
		x = (x ^ x>>27) * 0x94d049bb133111eb

		if x ^= x >> 31; x <= least {
			least, picked = x, text
		}
	}

	return picked
}

func (c choices) add(text string) {
	hash := fnv.New64a()
	hash.Write([]byte(text))
	c[text] = hash.Sum64()
}

func newMixer(tb testing.TB) *mixer {
	tb.Helper()

	m := &mixer{files: choices{}, pieces: map[string]choices{}}

	add := func(src string) {
		if parseSource(src) == nil {
			return
		}

		m.files.add(src)

		for _, p := range piecesOf(src) {
			if m.pieces[p.kind] == nil {
				m.pieces[p.kind] = choices{}
			}

			m.pieces[p.kind].add(src[p.start:p.end])
		}
	}

	add(oddForms)

	for _, f := range fixtures(tb) {
		for _, src := range f.src {
			add(src)
		}
	}

	return m
}

// file returns a golden file with some of its pieces replaced by others.
func (m *mixer) file(r *rand.Rand) string {
	return m.mix(r, m.files.pick(r.Uint64()), 1+r.IntN(8), func(string) bool { return true })
}

// typedFile is file for the golden files that compile alone. What it returns compiles too.
func (m *mixer) typedFile(r *rand.Rand, library *typetest.Library) string {
	compiles := func(src string) bool {
		problems, _ := library.Describe(map[string]string{"": src})
		return len(problems) == 0
	}

	src := m.files.pick(r.Uint64())
	for !compiles(src) {
		src = m.files.pick(r.Uint64())
	}

	return m.mix(r, src, 40, compiles)
}

func (m *mixer) mix(r *rand.Rand, src string, tries int, accept func(src string) bool) string {
	for range tries {
		all := piecesOf(src)
		at := all[r.IntN(len(all))]
		changed := src[:at.start] + m.pieces[at.kind].pick(r.Uint64()) + src[at.end:]

		if parseSource(changed) != nil && accept(changed) {
			src = changed
		}
	}

	return src
}

var mixes = flag.Int("mixes", 400, "how many random files the tests make")

// seeds returns the numbers from 0 up to n, or a few of them with the race detector.
func seeds(n int) []uint64 {
	all := make([]uint64, n)
	for i := range all {
		all[i] = uint64(i)
	}

	return sampled(all)
}

// eachMix runs a test with random numbers that are the same ones each time. The name of a subtest is the seed.
func eachMix(t *testing.T, test func(t *testing.T, r *rand.Rand)) {
	t.Helper()

	for _, seed := range seeds(*mixes) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) { test(t, rand.New(rand.NewPCG(seed, 0))) })
	}
}

var typed struct {
	sync.Once
	mixes []string
}

// typedMixes returns the files that typedFile makes with some seeds. It takes a while, so the tests share them.
func typedMixes(tb testing.TB) []string {
	tb.Helper()

	m, library := newMixer(tb), goldenLibrary(tb)

	typed.Do(func() {
		for _, seed := range seeds(*mixes / 4) {
			typed.mixes = append(typed.mixes, m.typedFile(rand.New(rand.NewPCG(seed, 0)), library))
		}
	})

	return typed.mixes
}

// showSource logs the code of a test that fails or panics.
func showSource(t *testing.T, src map[string]string) {
	t.Helper()

	t.Cleanup(func() {
		if t.Failed() {
			for name, text := range src {
				t.Logf("%s:\n%s", name, text)
			}
		}
	})
}

// No code makes a rule crash or hang, or say what cannot be. Fixes leave code, and all else as it was.
func TestMixedCode(t *testing.T) {
	t.Parallel()

	m := newMixer(t)

	eachMix(t, func(t *testing.T, r *rand.Rand) {
		src := map[string]string{"a.go": m.file(r)}
		if r.IntN(3) == 0 {
			src["b.go"] = m.file(r)
		}

		for _, text := range src {
			if _, err := format.Source([]byte(text)); err != nil {
				t.Skip("go/printer does not write it as it was: ", err)
			}
		}

		showSource(t, src)
		checkIssues(t, lint(t, New(everyRule(t), Options{}), src), src)

		checkFixesOf(t, New(everyRule(t), Options{Write: true, Unsafe: r.IntN(2) == 0}), src, nil)
	})
}

// Fixes keep the types right in code that nobody had in mind.
func TestFixesOfMixedCode(t *testing.T) {
	t.Parallel()

	library := goldenLibrary(t)

	for seed, text := range typedMixes(t) {
		for _, opts := range []Options{{Write: true}, {Write: true, Unsafe: true}} {
			t.Run(fmt.Sprintf("%d/%t", seed, opts.Unsafe), func(t *testing.T) {
				src := map[string]string{"a.go": text}
				showSource(t, src)

				checkFixesOf(t, New(everyRule(t), opts), src, library)
			})
		}
	}
}
