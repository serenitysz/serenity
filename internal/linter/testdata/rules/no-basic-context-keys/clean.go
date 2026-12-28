package sample

import (
	"context"
	"net/http"
)

const elsewhere = "elsewhere"

func named() string { return elsewhere }

type (
	userKey   struct{}
	traceKind int
	alias     = userKey
)

const (
	first traceKind = iota
	second
	third = traceKind(3)
)

var pointer = &userKey{}

func fine(ctx context.Context, any interface{}, keys map[string]traceKind) {
	context.WithValue(ctx, userKey{}, 1)
	context.WithValue(ctx, alias{}, 1)
	context.WithValue(ctx, &userKey{}, 1)
	context.WithValue(ctx, pointer, 1)
	context.WithValue(ctx, first, 1)
	context.WithValue(ctx, second, 1)
	context.WithValue(ctx, third, 1)
	context.WithValue(ctx, traceKind(1), 1)
	context.WithValue(ctx, http.ServerContextKey, 1)
	context.WithValue(ctx, any, 1)
	context.WithValue(ctx, keys["a"], 1)
	context.WithValue(ctx, "missing")
	context.WithCancel(ctx)
}

type fake struct{}

func (fake) WithValue(ctx context.Context, key, value any) {}

func shadowed(ctx context.Context) {
	context := fake{}
	context.WithValue(ctx, "user", 1)
}
