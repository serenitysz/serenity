package sample

import "context"

func fetch(ctx context.Context, name string) error { return ctx.Err() }

func only(ctx context.Context) error { return ctx.Err() }

func shared(ctx, parent context.Context, name string) {}

func separate(ctx context.Context, parent context.Context, name string) {}

func without(name string, id int) {}

func cancel(name string, stop context.CancelFunc) {}

func factory(name string, base func() context.Context) {}
