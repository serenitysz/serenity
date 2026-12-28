package sample

import (
	"encoding/json"
	"sync"
)

type good struct {
	name  string
	inner *user
}

func (g good) MarshalJSON() ([]byte, error) { return nil, nil }

func (g *good) UnmarshalJSON(data []byte) error {
	g.name = string(data)

	return nil
}

// A copy of the lock would be worse.
type locked struct {
	mu   sync.Mutex
	name string
}

func (l *locked) MarshalJSON() ([]byte, error) { return nil, nil }

// These do not need the address of their receiver.
type decoder func([]byte) error

func (d decoder) UnmarshalText(text []byte) error { return d(text) }

type wrapper struct{ target any }

func (w wrapper) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, w.target) }

type refuses struct{}

func (refuses) UnmarshalJSON([]byte) error { return nil }

func (g *good) MarshalBinary() ([]byte, error) { return nil, nil }

func (g *good) Marshal() ([]byte, error) { return nil, nil }

func MarshalJSON(g *good) ([]byte, error) { return nil, nil }
