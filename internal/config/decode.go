package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
)

// decode reads a config file into cfg, over the values it already has, and returns everything
// wrong with it. The types of cfg say what is valid: see internal/rules/config_types.go.
func decode(path string, data []byte, cfg *rules.LinterOptions) []exception.Problem {
	blankComments(data)

	d := decoder{path: path, data: data}

	if !json.Valid(data) {
		var (
			syntax *json.SyntaxError
			raw    json.RawMessage
		)

		err := json.Unmarshal(data, &raw)
		if errors.As(err, &syntax) {
			// The error counts the bytes read, the wrong one included.
			d.pos = max(0, min(int(syntax.Offset), len(data))-1)
		}

		d.report(d.pos, "", "invalid JSON: %v", err)

		return d.problems
	}

	d.space()
	d.value(reflect.ValueOf(cfg).Elem(), "")

	return d.problems
}

// decoder walks valid JSON along the config types. pos is the next byte to read.
type decoder struct {
	path     string
	data     []byte
	pos      int
	key      []string // of the value being read, from the root
	problems []exception.Problem
}

// report adds a problem at an offset. suggestion is what to write instead, or "".
func (d *decoder) report(offset int, suggestion, format string, args ...any) {
	before := d.data[:offset]

	d.problems = append(d.problems, exception.Problem{
		Path:       d.path,
		Line:       bytes.Count(before, []byte("\n")) + 1,
		Column:     len(before) - bytes.LastIndexByte(before, '\n'),
		Key:        strings.Join(d.key, "."),
		Message:    fmt.Sprintf(format, args...),
		Suggestion: suggestion,
	})
}

// value reads the value at pos into v, whose field has tag.
func (d *decoder) value(v reflect.Value, tag reflect.StructTag) {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))

			if use := v.Elem(); use.Kind() == reflect.Struct {
				if use = use.FieldByName("Use"); use.IsValid() {
					use.SetBool(true)
				}
			}
		}

		v = v.Elem()
	}

	start, first := d.pos, d.data[d.pos]

	switch kind := v.Kind(); {
	case kind == reflect.Struct && first == '{':
		d.object(v)
	case kind == reflect.Struct && first == '"' && isRule(v.Type()):
		// A rule can be only its severity.
		severity, _ := v.Type().FieldByName("Severity")
		d.text(v.FieldByIndex(severity.Index), severity.Tag)
	case kind == reflect.String && first == '"':
		d.text(v, tag)
	case kind == reflect.Slice && first == '[':
		d.list(v, tag)
	case kind == reflect.Bool && (first == 't' || first == 'f'):
		d.skip()
		v.SetBool(first == 't')
	case v.CanInt() || v.CanUint():
		d.number(v, tag)
	default:
		d.skip()

		want, suggestion := expected(v.Type(), tag), ""
		if isRule(v.Type()) {
			// What someone who writes a rule as a boolean means.
			suggestion = map[string]string{"true": "warn", "false": rules.SeverityOff}[string(d.data[start:d.pos])]
		}

		d.report(start, suggestion, "%s must be %s, not %s", d.name(), want, describe(d.data[start:d.pos]))
	}
}

// object reads the object at pos into the struct v.
func (d *decoder) object(v reflect.Value) {
	t := v.Type()
	seen := make([]string, 0, t.NumField())
	d.pos++

	for d.space(); d.data[d.pos] != '}'; d.space() {
		if d.data[d.pos] == ',' {
			d.pos++
			d.space()
		}

		start := d.pos
		key := d.string()

		d.space()
		d.pos++ // the colon
		d.space()

		d.key = append(d.key, key)

		field, ok := fieldByKey(t, key)

		switch {
		case !ok:
			d.unknown(start, t, key)
			d.skip()
		case slices.Contains(seen, key):
			d.report(start, "", "duplicate key %q; keep one of them", key)
			d.skip()
		default:
			seen = append(seen, key)
			known := len(d.problems)
			d.value(v.FieldByIndex(field.Index), field.Tag)

			if len(d.problems) == known {
				d.needs(start, v.FieldByIndex(field.Index), field.Tag)
			}
		}

		d.key = d.key[:len(d.key)-1]
	}

	d.pos++
}

// needs reports a rule that is on without the option that gives it something to check.
func (d *decoder) needs(start int, rule reflect.Value, tag reflect.StructTag) {
	option := tag.Get("needs")
	if option == "" {
		return
	}

	rule = rule.Elem()

	field, _ := fieldByKey(rule.Type(), option)
	if rule.FieldByName("Severity").String() == rules.SeverityOff || !rule.FieldByIndex(field.Index).IsNil() {
		return
	}

	d.report(start, "", "%s checks nothing without %q", d.name(), option)
}

func (d *decoder) list(v reflect.Value, tag reflect.StructTag) {
	list := reflect.MakeSlice(v.Type(), 0, 0)
	d.pos++

	for d.space(); d.data[d.pos] != ']'; d.space() {
		if d.data[d.pos] == ',' {
			d.pos++
			d.space()
		}

		item := reflect.New(v.Type().Elem()).Elem()
		d.value(item, tag)
		list = reflect.Append(list, item)
	}

	d.pos++
	v.Set(list)
}

// text reads the string at pos and checks it against the tag of its field.
func (d *decoder) text(v reflect.Value, tag reflect.StructTag) {
	start := d.pos
	s := d.string()
	v.SetString(s)

	if enum := tag.Get("enum"); enum != "" {
		values := strings.Split(enum, ",")
		if slices.Contains(values, s) {
			return
		}

		if closest := suggest.Closest(s, values); closest != "" {
			d.report(start, closest, "unknown value %q for %s; did you mean %q?", s, d.name(), closest)
		} else {
			d.report(start, "", "unknown value %q for %s; use %s", s, d.name(), oneOf(values))
		}

		return
	}

	switch tag.Get("check") {
	case "glob":
		if err := rules.ValidateExclude(s); err != nil {
			d.report(start, "", "%s: %v", d.name(), err)
		}
	case "regexp":
		if _, err := regexp.Compile(s); err != nil {
			d.report(start, "", "%s is not a valid regular expression: %v", d.name(), err)
		}
	}
}

func (d *decoder) number(v reflect.Value, tag reflect.StructTag) {
	start := d.pos
	d.skip()
	text := string(d.data[start:d.pos])

	if v.CanUint() {
		if n, err := strconv.ParseUint(text, 10, v.Type().Bits()); err == nil {
			v.SetUint(n)
			return
		}
	} else if n, err := strconv.ParseInt(text, 10, v.Type().Bits()); err == nil && n >= lowest(tag) {
		v.SetInt(n)
		return
	}

	d.report(start, "", "%s must be %s, not %s", d.name(), expected(v.Type(), tag), describe(d.data[start:d.pos]))
}

// lowest returns the smallest number a field takes.
func lowest(tag reflect.StructTag) int64 {
	n, _ := strconv.ParseInt(tag.Get("min"), 10, 64)
	return n
}

// expected describes the values of a type.
func expected(t reflect.Type, tag reflect.StructTag) string {
	switch t.Kind() {
	case reflect.Bool:
		return "true or false"
	case reflect.String:
		if enum := tag.Get("enum"); enum != "" {
			return oneOf(strings.Split(enum, ","))
		}

		return "a string"
	case reflect.Slice:
		return "a list of strings"
	case reflect.Struct:
		if isRule(t) {
			severity, _ := t.FieldByName("Severity")
			return oneOf(append(strings.Split(severity.Tag.Get("enum"), ","), "")) + "an object"
		}

		return "an object"
	default:
		if t.Kind() == reflect.Uint16 {
			return "a whole number from 0 to 65535"
		}

		return fmt.Sprintf("a whole number, at least %d", lowest(tag))
	}
}

// oneOf lists values: "a", "b" or "c". An empty last value leaves its place to the caller.
func oneOf(values []string) string {
	var b strings.Builder

	for i, value := range values {
		switch {
		case i == 0:
		case i == len(values)-1:
			b.WriteString(" or ")
		default:
			b.WriteString(", ")
		}

		if value != "" {
			b.WriteString(strconv.Quote(value))
		}
	}

	return b.String()
}

// maxShown is the length up to which an error repeats a value.
const maxShown = 40

func describe(value []byte) string {
	switch {
	case value[0] == '{':
		return "an object"
	case value[0] == '[':
		return "a list"
	case len(value) > maxShown:
		return "a string"
	default:
		return string(value)
	}
}

// name returns what is being read as the messages show it.
func (d *decoder) name() string {
	if len(d.key) == 0 {
		return "the config"
	}

	return strings.Join(d.key, ".")
}

func (d *decoder) space() {
	for d.pos < len(d.data) {
		switch d.data[d.pos] {
		case ' ', '\t', '\n', '\r':
			d.pos++
		default:
			return
		}
	}
}

// string reads the string at pos.
func (d *decoder) string() string {
	raw := d.data[d.pos : d.pos+stringLength(d.data[d.pos:])]
	d.pos += len(raw)

	if bytes.IndexByte(raw, '\\') < 0 {
		return string(raw[1 : len(raw)-1])
	}

	var s string
	_ = json.Unmarshal(raw, &s) // it is valid JSON

	return s
}

// skip moves past the value at pos.
func (d *decoder) skip() {
	for depth := 0; d.pos < len(d.data); {
		switch d.data[d.pos] {
		case '"':
			d.pos += stringLength(d.data[d.pos:])
		case '{', '[':
			depth++
			d.pos++

			continue
		case '}', ']':
			depth--
			d.pos++
		case ',', ':', ' ', '\t', '\n', '\r':
			d.pos++
			continue
		default: // a number, true, false or null
			for d.pos < len(d.data) && !bytes.ContainsRune([]byte(",]} \t\n\r"), rune(d.data[d.pos])) {
				d.pos++
			}
		}

		if depth == 0 {
			return
		}
	}
}
