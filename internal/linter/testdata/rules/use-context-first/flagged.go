package sample

import (
	"context"
	"testing"
)

type store struct{}

func load(name string, ctx context.Context) error { // want `parameter "ctx" in function "load" has type context.Context and must be the first parameter`
	return ctx.Err()
}

func (s *store) save(name, value string, ctx context.Context, retries int) error { // want `parameter "ctx" in function "save" has type context.Context and must be the first parameter`
	return ctx.Err()
}

func pointer(id int, ctx *context.Context) {} // want `parameter "ctx" in function "pointer" has type context.Context and must be the first parameter`

func unnamed(int, context.Context) {} // want `parameter #2 in function "unnamed" has type context.Context and must be the first parameter`

func both(id int, ctx, parent context.Context) {} // want `parameter "ctx" in function "both" has type context.Context and must be the first parameter`

func two(id int, ctx context.Context, name string, parent context.Context) {} // want `parameter "ctx" in function "two" has type context.Context and must be the first parameter` `parameter "parent" in function "two" has type context.Context and must be the first parameter`

func late(ctx context.Context, id int, parent context.Context) {} // want `parameter "parent" in function "late" has type context.Context and must be the first parameter`

func third(first, second context.Context, id int, last context.Context) {} // want `parameter "last" in function "third" has type context.Context and must be the first parameter`

func helperLate(t *testing.T, ctx context.Context, name string, parent context.Context) {} // want `parameter "parent" in function "helperLate" has type context.Context and must be the first parameter`

// want `parameter "ctx" in function "testHelper" has type context.Context and must be the first parameter`
func testHelper(t *testing.T, name string, ctx context.Context) {}
