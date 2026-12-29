package config

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/serenitysz/serenity/internal/version"
)

// field is a field of a struct that a config sets.
type field struct {
	reflect.StructField

	key      string
	required string // the tag with that name
	common   bool   // whether every rule takes it, when it is a setting of one
}

// known has the fields of each struct of a config: reflect makes new ones each time.
var known sync.Map

func fieldsOf(t reflect.Type) []field {
	if all, ok := known.Load(t); ok {
		return all.([]field)
	}

	var all []field

	for f := range t.Fields() {
		if key, _, _ := strings.Cut(f.Tag.Get("json"), ","); key != "-" {
			all = append(all, field{f, key, f.Tag.Get("required"), f.Tag.Get("doc") != ""})
		}
	}

	known.Store(t, all)

	return all
}

// fieldByKey returns the field of the struct type t that a key sets, or nil, and its tags. When t has the
// settings of a rule, it must be one that the rule takes, and has the tags that the rule gives it.
func fieldByKey(t reflect.Type, rule *rules.RuleMetadata, key string) (*field, reflect.StructTag) {
	all := fieldsOf(t)

	i := slices.IndexFunc(all, func(f field) bool { return f.key == key })
	if i < 0 {
		return nil, ""
	}

	if rule != nil {
		if setting := rule.Setting(key); setting != nil {
			return &all[i], setting.Values + " " + all[i].Tag
		} else if !all[i].common {
			return nil, ""
		}
	}

	return &all[i], all[i].Tag
}

// setting is a key of the config and the object it goes in.
type setting struct {
	parent string // such as linter.rules
	key    string
}

// settings returns the keys of t, which is at parent, and of the objects in it. Those of a rule and
// of an override are not among them.
func settings(t reflect.Type, parent string) []setting {
	var all []setting

	for _, field := range fieldsOf(t) {
		all = append(all, setting{parent, field.key})
		path := strings.TrimPrefix(parent+"."+field.key, ".")

		switch field.Type.Kind() {
		case reflect.Struct:
			all = append(all, settings(field.Type, path)...)
		case reflect.Map:
			for _, name := range rules.LintRules() {
				all = append(all, setting{path, name})
			}
		}
	}

	return all
}

// unknownKey reports a key that an object of type t does not have. When it has the settings of a
// rule, rule is not nil.
func (d *decoder) unknownKey(offset int, key string, t reflect.Type, rule *rules.RuleMetadata) {
	var here []string

	for _, field := range fieldsOf(t) {
		if rule == nil || field.common || rule.Setting(field.key) != nil {
			here = append(here, field.key)
		}
	}

	switch {
	case rule == nil && d.belongsElsewhere(offset, "key", key, here):
	case d.misspelled(offset, "key", key, here):
	case rule != nil && key == "exclude":
		d.report(offset, "", "unknown key %q; to change a rule for some files, use linter.overrides", key)
	default:
		for i, name := range here {
			here[i] = strconv.Quote(name)
		}

		d.report(offset, "", "unknown key %q; the keys here are %s", key, strings.Join(here, ", "))
	}
}

func (d *decoder) unknownRule(offset int, name string) {
	names := rules.LintRules()

	if !d.belongsElsewhere(offset, "rule", name, names) && !d.misspelled(offset, "rule", name, names) {
		d.report(offset, "", "unknown rule %q; the rules are in %s", name, version.DocsURL+"docs/rules")
	}
}

// misspelled reports a key that is close to one of those that the object has.
func (d *decoder) misspelled(offset int, what, key string, here []string) bool {
	closest := suggest.Closest(key, here)
	if closest != "" {
		d.report(offset, closest, "unknown %s %q; did you mean %q?", what, key, closest)
	}

	return closest != ""
}

// belongsElsewhere reports a key that is closer to one of another object than to those of its own,
// which are here.
func (d *decoder) belongsElsewhere(offset int, what, key string, here []string) bool {
	all := settings(reflect.TypeFor[rules.Config](), "")
	distance := suggest.Distance(key, suggest.Closest(key, here))

	var found setting

	for _, s := range all {
		if n := suggest.Distance(key, s.key); n >= 0 && (distance < 0 || n < distance) {
			found, distance = s, n
		}
	}

	// A name that several objects have, such as use, says nothing about where this one goes.
	repeated := func(s setting) bool { return s.key == found.key && s != found }

	if found.key == "" || slices.ContainsFunc(all, repeated) {
		return false
	}

	// An override has rules of its own.
	if found.parent == "linter.rules" && slices.Contains(here, "rules") {
		found.parent = strings.Join(d.key[:len(d.key)-1], ".") + ".rules"
	}

	where := found.parent
	if where == "" {
		where = "the top level"
	}

	suggestion := strings.TrimPrefix(found.parent+"."+found.key, ".")

	if key == found.key {
		d.report(offset, suggestion, "%q goes in %s", key, where)
	} else {
		d.report(offset, suggestion, "unknown %s %q; did you mean %q, in %s?", what, key, found.key, where)
	}

	return true
}
