package sample

import (
	"context"
	"io/fs"
	"path/filepath"
	"time"
)

const (
	defaultURL = "https://example.com"
	size       = 512
)

type server struct{ url string }

func load(ctx context.Context, url string) error { return nil }

func connect(b []byte) ([]byte, error) { return b, nil }

func newURL() string { return defaultURL }

// Nothing has read these.
func first(url string) string {
	url = defaultURL // want `this drops the value that the caller passes as "url", and nothing has read it yet; read it first, or use a new variable`

	return url
}

func withCancel(ctx context.Context) error {
	ctx, cancel := context.WithCancel(context.Background()) // want `this drops the value that the caller passes as "ctx", and nothing has read it yet; read it first, or use a new variable`
	defer cancel()

	return load(ctx, defaultURL)
}

func short(name string, urls []string) ([]string, error) {
	urls, err := filepath.Glob(name) // want `this drops the value that the caller passes as "urls", and nothing has read it yet; read it first, or use a new variable`
	if err != nil {
		return nil, err
	}

	return urls, nil
}

func later(name string, id int) (int, string) {
	println(name)

	other := id + 1
	name = "a" // want `this drops the value that the caller passes as "name"; use a new variable`

	id = other
	return id, name
}

func fromTheReceiver(s server, url string) string {
	url = s.url // want `this drops the value that the caller passes as "url", and nothing has read it yet; read it first, or use a new variable`

	return url
}

func (s *server) method(a, b int) int {
	b = a * 2   // want `this drops the value that the caller passes as "b", and nothing has read it yet; read it first, or use a new variable`
	a, b = 1, 2 // want `this drops the value that the caller passes as "a"; use a new variable`

	return a + b // The first line of the function took b already.
}

func walk(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		info, err := d.Info() // want `this drops the value that the caller passes as "err", and nothing has read it yet; read it first, or use a new variable`
		if err != nil {
			return err
		}

		println(info.Name())

		return nil
	})
}

func generic[T any](list []T, item T) []T {
	list = nil // want `this drops the value that the caller passes as "list", and nothing has read it yet; read it first, or use a new variable`
	list = append(list, item)

	return list
}

func variadic(rest ...int) int {
	rest = []int{1, 2} // want `this drops the value that the caller passes as "rest", and nothing has read it yet; read it first, or use a new variable`

	return len(rest)
}

func имя(число int) int {
	число = 5 // want `this drops the value that the caller passes as "число", and nothing has read it yet; read it first, or use a new variable`

	return число
}

// These come from nothing in the function.
func afterUse(ctx context.Context, url string) error {
	if err := load(ctx, url); err != nil {
		return err
	}

	url = defaultURL           // want `this drops the value that the caller passes as "url"; use a new variable`
	ctx = context.Background() // want `this drops the value that the caller passes as "ctx"; use a new variable`

	return load(ctx, url)
}

func roundTrip(b []byte) ([]byte, error) {
	if _, err := connect(b); err != nil {
		return nil, err
	}

	b = make([]byte, size) // want `this drops the value that the caller passes as "b"; use a new variable`

	return connect(b)
}

func called(now time.Time, url string) (time.Time, string) {
	println(now.String(), url)

	now = time.Now() // want `this drops the value that the caller passes as "now"; use a new variable`
	url = newURL()   // want `this drops the value that the caller passes as "url"; use a new variable`

	return now, url
}

func inLiteral() {
	run := func(n int) int {
		println(n)

		n = 10 // want `this drops the value that the caller passes as "n"; use a new variable`

		return n
	}

	run(1)
}

func inTwo(n int, name string) (int, string) {
	println(n, name)

	n, name = 1, "a" // want `this drops the value that the caller passes as "n"; use a new variable` `this drops the value that the caller passes as "name"; use a new variable`

	return n, name
}
