package config

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
)

// notImplemented holds keys that earlier builds took and ignored. They get an error of their
// own: a setting that does nothing is worse than one that is missing.
var notImplemented = []string{
	"bannedChars", "commentSpacing", "cyclomaticComplexity", "extends", "fileHeader", "git", "maxNestingDepth",
	"noErrorShadowing", "packageComments", "preferEarlyReturn", "redundantErrorCheck", "simplifyBooleanReturn",
	"unusedParams", "unusedReceiver",
}

// fieldByKey returns the field of the struct type t that a key sets.
func fieldByKey(t reflect.Type, key string) (reflect.StructField, bool) {
	for i := range t.NumField() {
		if field := t.Field(i); keyOf(field) == key {
			return field, key != "-"
		}
	}

	return reflect.StructField{}, false
}

func keyOf(field reflect.StructField) string {
	key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return key
}

// isRule reports whether t holds the settings of a rule.
func isRule(t reflect.Type) bool {
	if t.Kind() != reflect.Struct {
		return false
	}

	_, ok := t.FieldByName("Severity")

	return ok
}

// setting is a key of the config and the object it goes in.
type setting struct {
	parent string // such as linter.rules
	key    string
	rule   string // the command-line name of a rule, or ""
}

func (s setting) distance(name string) int {
	d := suggest.Distance(name, s.key)
	if s.rule == "" || d == 0 {
		return d
	}

	if byRule := suggest.Distance(name, s.rule); byRule >= 0 && (d < 0 || byRule < d) {
		return byRule
	}

	return d
}

// settings returns the keys of t, which is at parent, and with nested those of the objects in
// it too, except the options of rules.
func settings(t reflect.Type, parent string, nested bool) []setting {
	var all []setting

	for i := range t.NumField() {
		field := t.Field(i)

		key := keyOf(field)
		if key == "-" {
			continue
		}

		all = append(all, setting{parent: parent, key: key, rule: field.Tag.Get("rule")})

		if !nested {
			continue
		}

		inner := field.Type
		if inner.Kind() == reflect.Pointer {
			inner = inner.Elem()
		}

		if inner.Kind() == reflect.Struct && !isRule(inner) {
			all = append(all, settings(inner, strings.TrimPrefix(parent+"."+key, "."), nested)...)
		}
	}

	return all
}

// unknown reports a key that the object of type t does not have, with the setting it most
// likely stands for: a key of the object, one that is not implemented, or one of another object.
func (d *decoder) unknown(offset int, t reflect.Type, key string) {
	if key == "assistance" {
		d.report(offset, "", `%q was removed: delete it, and apply fixes with "serenity check --write"`, key)
		return
	}

	parent := strings.Join(d.key[:len(d.key)-1], ".")
	here := settings(t, parent, false)
	found, distance := closest(key, here)

	if name := suggest.Closest(key, notImplemented); name != "" && !isRule(t) {
		if n := suggest.Distance(key, name); distance < 0 || n < distance {
			if n == 0 {
				d.report(offset, "", "%q is not implemented yet; remove it", name)
			} else {
				d.report(offset, "", "unknown key %q; %q is not implemented yet, so remove it", key, name)
			}

			return
		}
	}

	if !isRule(t) {
		// Names that several objects have, such as use, say nothing about where this one goes.
		all := settings(reflect.TypeFor[rules.LinterOptions](), "", true)
		if other, n := closest(key, all); n >= 0 && (distance < 0 || n < distance) && count(all, other.key) == 1 {
			where := other.parent
			if where == "" {
				where = "the top level"
			}

			suggestion := strings.TrimPrefix(other.parent+"."+other.key, ".")

			if key == other.key {
				d.report(offset, suggestion, "%q goes in %s", key, where)
			} else {
				d.report(offset, suggestion, "unknown key %q; did you mean %q, in %s?", key, other.key, where)
			}

			return
		}
	}

	if distance >= 0 {
		d.report(offset, found.key, "unknown key %q; did you mean %q?", key, found.key)
		return
	}

	keys := make([]string, len(here))
	for i, s := range here {
		keys[i] = strconv.Quote(s.key)
	}

	d.report(offset, "", "unknown key %q; the keys here are %s", key, strings.Join(keys, ", "))
}

// closest returns the setting that name most likely stands for and how many typos away it is,
// or -1 when none is close.
func closest(name string, all []setting) (setting, int) {
	var best setting

	distance := -1

	for _, s := range all {
		if d := s.distance(name); d >= 0 && (distance < 0 || d < distance) {
			best, distance = s, d
		}
	}

	return best, distance
}

func count(all []setting, key string) int {
	n := 0

	for _, s := range all {
		if s.key == key {
			n++
		}
	}

	return n
}
