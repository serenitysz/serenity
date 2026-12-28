package sample

import (
	"context"
	"testing"
)

func fetch(ctx context.Context, name string) error { return ctx.Err() }

func only(ctx context.Context) error { return ctx.Err() }

func shared(ctx, parent context.Context, name string) {}

func separate(ctx context.Context, parent context.Context, name string) {}

func without(name string, id int) {}

func cancel(name string, stop context.CancelFunc) {}

func factory(name string, base func() context.Context) {}

// Test helpers take the test first.
func helper(t *testing.T, ctx context.Context) {}

func anyHelper(tb testing.TB, ctx context.Context, name string) {}

func nestedHelper(t *testing.T, ctx context.Context, parent context.Context, name string) {}

// Context is a type of this package.
type Context struct{}

func local(name string, ctx Context) {}

var callback = func(name string, ctx context.Context) {}

type server interface {
	Serve(name string, ctx context.Context)
}
