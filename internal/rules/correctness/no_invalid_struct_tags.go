package correctness

import (
	"go/ast"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// The messages of NoInvalidStructTags.
const (
	malformedTag = iota
	repeatedKey
	repeatedName
	unknownOption
	tooNewOption
	unexportedField
	dashWithOptions
	wrongDefault
)

// omitzeroMinor is the version of Go whose encoding/json knows omitzero: those before it ignore it.
const omitzeroMinor = 24

// usualNames is the room for the names in the tags of a struct: most have fewer.
const usualNames = 32

// tagPair is a key of a struct tag with its value.
type tagPair struct{ key, value string }

// tagName is the name of a field for the packages that read a key of its tag.
type tagName struct{ key, name string }

// NoInvalidStructTags returns the check for struct tags that do not say what they look like: a part of them is
// malformed, repeated or unknown, and the packages that read them ignore it. allow has the keys to leave alone,
// and options to accept, such as json:inline.
func NoInvalidStructTags(allow []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) { checkTags(runner, node.(*ast.StructType), allow) }
}

func checkTags(runner *rules.Runner, n *ast.StructType, allow []string) {
	names := make([]tagName, 0, usualNames)

	for _, field := range n.Fields.List {
		if field.Tag == nil {
			continue
		}

		tag, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			continue
		}

		for rest := strings.TrimLeft(tag, " "); rest != ""; {
			pair, after, ok := cutPair(rest)
			if !ok {
				runner.Report(field.Tag.Pos(), rules.Issue{ArgInt1: malformedTag})
				break
			}

			rest = after
			key := pair.key

			if slices.Contains(allow, key) {
				continue
			}

			kind, text := checkPair(runner, field, pair, allow)

			if _, again := reflect.StructTag(rest).Lookup(key); again {
				kind = repeatedKey
			} else if name := nameFor(field, pair); name.name != "" && kind != unexportedField {
				if kind == 0 && (slices.Contains(names, name) || len(field.Names) > 1) {
					kind, text = repeatedName, name.name
				}

				names = append(names, name)
			}

			if kind != 0 {
				runner.Report(field.Tag.Pos(), rules.Issue{ArgInt1: uint32(kind), ArgStr1: rules.PackContext2(key, text)})
			}
		}
	}
}

// cutPair splits a struct tag after its first key and value, as reflect reads it. It does not do so when the
// tag is malformed there.
func cutPair(tag string) (pair tagPair, after string, ok bool) {
	colon := strings.IndexFunc(tag, func(r rune) bool { return r <= ' ' || r == ':' || r == '"' || r == '\x7f' })
	if colon <= 0 || tag[colon] != ':' {
		return tagPair{}, "", false
	}

	quoted, err := strconv.QuotedPrefix(tag[colon+1:])
	if err != nil || quoted[0] != '"' {
		return tagPair{}, "", false
	}

	after = tag[colon+1+len(quoted):]
	value, err := strconv.Unquote(quoted)

	return tagPair{tag[:colon], value}, strings.TrimLeft(after, " "), err == nil && (after == "" || after[0] == ' ')
}

// checkPair returns the message for what the tag of a field has for a key, and the text that it is about. The
// message is 0 when there is nothing wrong.
func checkPair(runner *rules.Runner, field *ast.Field, pair tagPair, allow []string) (kind int, text string) {
	key, value := pair.key, pair.value

	if key == "default" && !isValueOf(field.Type, value) {
		return wrongDefault, value
	}

	known := optionsOf(key)
	if known == "" || value == "" || value == "-" {
		return 0, ""
	}

	// Some packages read the options of a field such as _struct for all of them.
	if len(field.Names) > 0 && !field.Names[0].IsExported() && field.Names[0].Name[0] != '_' {
		return unexportedField, field.Names[0].Name
	}

	name, options, _ := strings.Cut(value, ",")

	switch {
	case key == "asn1":
		options = value // it has no name
	case name == "-" && options != "":
		return dashWithOptions, ""
	}

	for option := range strings.SplitSeq(options, ",") {
		switch {
		case strings.HasPrefix(option, "format:"):
			return 0, "" // it can have commas, and it is the last one
		case key == "json" && option == "omitzero" && !runner.HasGo(omitzeroMinor):
			return tooNewOption, option
		case option != "" && !isKnownOption(known, option) && !slices.Contains(allow, key+":"+option):
			return unknownOption, option
		}
	}

	return 0, ""
}

// isKnownOption reports whether an option is one of a list.
func isKnownOption(known, option string) bool {
	for name := range strings.FieldsSeq(known) {
		name, isNumber := strings.CutSuffix(name, "0")

		value, ok := strings.CutPrefix(option, name)
		if isNumber {
			ok = ok && strings.Trim(value, "-0123456789") == ""
		}

		if ok && (value != "") == strings.ContainsAny(name, "=:") {
			return true
		}
	}

	return false
}

// optionsOf returns the options that the packages for a key of struct tags take, or "" for another key. One
// that ends in = or in : has a value, and one that ends in 0 a number.
func optionsOf(key string) string {
	switch key {
	case "asn1":
		return "application default:0 explicit generalized ia5 numeric omitempty optional printable private set " +
			"tag:0 utc utf8"
	case "bson":
		return "inline minsize omitempty truncate"
	case "cbor":
		return "keyasint omitempty omitzero toarray"
	case "codec":
		return "float int omitempty omitemptyarray string toarray uint"
	case "datastore":
		return "flatten noindex omitempty"
	case "json":
		return "case: embed format: inline omitempty omitzero string unknown"
	case "mapstructure":
		return "deep omitempty omitzero remain squash"
	case "properties":
		return "default= layout="
	case "toml":
		return "commented inline literal multiline omitempty omitzero"
	case "url":
		return "brackets comma int numbered omitempty semicolon space unix unixmilli unixnano"
	case "xml":
		return "any attr cdata chardata comment innerxml omitempty typeattr"
	case "yaml":
		return "alias alias= anchor anchor= flow inline omitempty omitzero"
	}

	return ""
}

// nameFor returns the name that a tag gives a field, when no other field can have the same one.
func nameFor(field *ast.Field, pair tagPair) tagName {
	key := pair.key
	name, options, _ := strings.Cut(pair.value, ",")

	switch key {
	case "bson", "cbor", "codec", "json", "spanner", "toml", "yaml":
	case "xml":
		// An attribute can have the name of an element, and XMLName has that of the struct itself.
		if strings.Contains(options, "attr") {
			key = "xml attr"
		} else if len(field.Names) > 0 && field.Names[0].Name == "XMLName" {
			return tagName{}
		}
	default:
		return tagName{}
	}

	if pair.value == "-" {
		name = "" // it is left out
	}

	return tagName{key, name}
}

// isValueOf reports whether a type, when it is a number or a bool, has the value of a default tag. One such as
// ${port} is not the value yet.
func isValueOf(typ ast.Expr, value string) bool {
	id, ok := typ.(*ast.Ident)
	if !ok || !rules.IsBasicType(id.Name) || value == "" || value == "-" || strings.ContainsAny(value, "${") {
		return true
	}

	var err error

	switch name := id.Name; {
	case name == "bool":
		_, err = strconv.ParseBool(value)
	case strings.HasPrefix(name, "int"):
		_, err = strconv.ParseInt(value, 0, 64)
	case strings.HasPrefix(name, "uint"):
		_, err = strconv.ParseUint(value, 0, 64)
	case strings.HasPrefix(name, "float"):
		_, err = strconv.ParseFloat(value, 64)
	}

	return err == nil
}
