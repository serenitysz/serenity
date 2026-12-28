package sample

import (
	"errors"
	"fmt"
	"testing"
)

var errKind = errors.New(fmt.Sprintf("kind %d", 1)) // want `use fmt.Errorf(...) instead of errors.New(fmt.Sprintf(...))`

func missing(id int, args ...any) error {
	if id == 0 {
		return errors.New(fmt.Sprintf("no user %d in %v", id, args)) // want `use fmt.Errorf(...) instead of errors.New(fmt.Sprintf(...))`
	}

	return errors.New(fmt.Sprintf("only %d", args...)) // want `use fmt.Errorf(...) instead of errors.New(fmt.Sprintf(...))`
}

func check(t *testing.T, b *testing.B, tb testing.TB) {
	t.Error(fmt.Sprintf("got %d", 1))  // want `use t.Errorf(...) instead of t.Error(fmt.Sprintf(...))`
	t.Fatal(fmt.Sprintf("got %d", 1))  // want `use t.Fatalf(...) instead of t.Fatal(fmt.Sprintf(...))`
	b.Log(fmt.Sprintf("took %d", 1))   // want `use b.Logf(...) instead of b.Log(fmt.Sprintf(...))`
	tb.Skip(fmt.Sprintf("on %s", "x")) // want `use tb.Skipf(...) instead of tb.Skip(fmt.Sprintf(...))`

	// want `use t.Errorf(...) instead of t.Error(fmt.Sprintf(...))`
	t.Error(fmt.Sprintf("got %d", 1 /* the first */))

	t.Run("in", func(t *testing.T) {
		t.Error(fmt.Sprintf("got %d", 1)) // want `use t.Errorf(...) instead of t.Error(fmt.Sprintf(...))`
	})
}
