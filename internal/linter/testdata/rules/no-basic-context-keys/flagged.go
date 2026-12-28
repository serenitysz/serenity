package sample

import (
	"context"
	other "context"
)

type userID int

const (
	traceKey        = "trace"
	depthKey uint8  = iota
	nameKey  string = "name"
)

var localeKey = traceKey

func keys(ctx context.Context, name string, n int) {
	context.WithValue(ctx, "user", n)       // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, 1, n)            // want `context key has type int, which other packages can use too; declare a type for it`
	context.WithValue(ctx, 'u', n)          // want `context key has type rune, which other packages can use too; declare a type for it`
	context.WithValue(ctx, 1.5, n)          // want `context key has type float64, which other packages can use too; declare a type for it`
	context.WithValue(ctx, true, n)         // want `context key has type bool, which other packages can use too; declare a type for it`
	context.WithValue(ctx, traceKey, n)     // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, depthKey, n)     // want `context key has type uint8, which other packages can use too; declare a type for it`
	context.WithValue(ctx, nameKey, n)      // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, localeKey, n)    // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, name, n)         // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, "u"+name, n)     // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, (name), n)       // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, string(name), n) // want `context key has type string, which other packages can use too; declare a type for it`
	other.WithValue(ctx, n > 1, n)          // want `context key has type bool, which other packages can use too; declare a type for it`
	context.WithValue(ctx, elsewhere, n)    // want `context key has type string, which other packages can use too; declare a type for it`
	context.WithValue(ctx, named(), n)      // want `context key has type string, which other packages can use too; declare a type for it`
}
