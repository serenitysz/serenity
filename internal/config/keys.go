package config

import (
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/serenitysz/serenity/internal/version"
)

// fieldByKey returns the field of the struct type t that a key sets. When t has the settings of a
// rule, it must be one that the rule takes, and has the tags that the rule gives it.
func fieldByKey(t reflect.Type, rule *rules.RuleMetadata, key string) (reflect.StructField, bool) {
	for field := range t.Fields() {
		if keyOf(field) != key || !takes(rule, field) {
			continue
		}

		if rule != nil {
			if setting := rule.Setting(key); setting != nil {
				field.Tag = setting.Values + " " + field.Tag
			}
		}

		return field, true
	}

	return reflect.StructField{}, false
}

// takes reports whether a config can have a field. Without a doc, it is one of the settings of only some
// rules.
func takes(rule *rules.RuleMetadata, field reflect.StructField) bool {
	key := keyOf(field)
	return key != "-" && (rule == nil || field.Tag.Get("doc") != "" || rule.Setting(key) != nil)
}

func keyOf(field reflect.StructField) string {
	key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return key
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

	for field := range t.Fields() {
		key := keyOf(field)
		if key == "-" {
			continue
		}

		all = append(all, setting{parent, key})
		path := strings.TrimPrefix(parent+"."+key, ".")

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

	for field := range t.Fields() {
		if takes(rule, field) {
			here = append(here, keyOf(field))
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
