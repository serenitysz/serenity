package sample

import (
	"io"
	"time"
)

type List[t any] struct{ items []t }

func (l *List[t]) First() (item t) { return item }

func (l List[_]) Len() int { return len(l.items) }

func Map[k comparable, v any](m map[k]v) []v { return nil }

func Error() error { return nil }

func Any() (any, bool, rune) { return nil, false, 0 }

func Reader() (io.Reader, *time.Time) { return nil, nil }

func Func() func() client { return nil }

func hidden() client { return client{} }

func (c client) Copy() client { return c }

func Nothing() {}

type reader = io.Reader

type readers = map[string]*reader

func Open() (*reader, readers) { return nil, nil }
