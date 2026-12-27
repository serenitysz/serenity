package sample

import (
	"flag"

	"example.com/registry"
)

func plain(ok, other bool, a, b int) bool {
	if ok || !other {
		return true
	}

	ok = false

	return ok == other || a == b
}

// Only comparisons with a literal are simplified.
func logical(ok bool) bool {
	return ok && true
}

type option interface{ apply() }

type options = map[string]any

var fallback any = true

// An interface is not a condition: these comparisons cannot be simplified.
func interfaces(v any, w interface{}, o option, set map[string]any, opts options, list []any) bool {
	stored := set["a"]

	if v == true || w != false || o == nil || fallback == true || stored == true {
		return set["b"] == true || opts["c"] == true || list[0] == false
	}

	return get() == true
}

func get() any { return nil }

// The results of other packages may be interfaces: nothing in this one tells.
func others(in any, value flag.Getter) bool {
	set, ok := in.(map[string]any)
	if !ok {
		return false
	}

	for _, v := range set {
		if v == false {
			return false
		}
	}

	stored, _ := set["a"]
	loaded, _ := registry.Load("key")

	return stored == true || loaded == true || registry.Get("key") == true || value.Get() == true
}
