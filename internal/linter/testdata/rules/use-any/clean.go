package sample

type (
	short   any
	shorts  map[string]any
	named   interface{ Name() string }
	embeds  interface{ named }
	number  interface{ ~int | ~float64 }
	bounded interface{ comparable }
	noted   interface { /* what a plugin gives */
	}
	explained interface {
		// Whatever the caller has.
	}
)

// A type parameter can have the name, and then any is another type.
type pair[any interface{}] struct{ left, right interface{} }

func (p pair[any]) swap(to func(interface{}) interface{}) {}

func (p *pair[any]) same() interface{} { return nil }

type table[K comparable, any interface{}] map[K]interface{}

func (t table[K, any]) get(key K) interface{} { return t[key] }

func generic[any interface{}](v any) interface{} { return v }

func parameter(any int) {
	var _ interface{} = any
}

func variable() {
	any := 1

	{
		var _ interface{} = any
	}
}

func symbol(v error) {
	switch any := v.(type) {
	case interface{ Timeout() bool }:
		var _ interface{} = any
	}
}

func inner() {
	type any = int

	var _ map[string]interface{}
}
