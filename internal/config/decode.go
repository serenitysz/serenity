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

// decoder reads the text of a config file along the types of a config, which say what is valid: see
// internal/rules/config.go. pos is the next byte to read.
type decoder struct {
	wd       string // the current folder
	file     string // the absolute path
	dir      string // the folder of the file
	data     []byte
	pos      int
	key      []string // of the value being read, from the root
	lines    Lines    // of the file, or nil
	problems []exception.Problem

	// idle has a problem for each rule that is on without the setting that it needs. It is none when the
	// rule is among those chosen, in this file or in another one of the config.
	idle   map[string]exception.Problem
	chosen map[string]bool

	// apart is set when the code is not in the folder of the file, which no pattern can start from then.
	apart bool
}

// prepare gets the text ready to be read. It reports text that is not JSON, and leaves an empty object of it.
func (d *decoder) prepare() {
	blankComments(d.data)

	if json.Valid(d.data) {
		return
	}

	var (
		syntax *json.SyntaxError
		raw    json.RawMessage
	)

	err := json.Unmarshal(d.data, &raw)
	if errors.As(err, &syntax) {
		// The error counts the bytes read, the wrong one included.
		d.pos = max(0, min(int(syntax.Offset), len(d.data))-1)
	}

	d.report(d.pos, "", "invalid JSON: %v", err)
	d.data, d.pos = []byte("{}"), 0
}

// read reads the whole text into a config.
func (d *decoder) read(cfg *rules.Config) {
	d.space()
	d.value(reflect.ValueOf(cfg).Elem(), "")
}

// base is a file that a config extends.
type base struct {
	name  string // as the config has it
	key   string // extends, or extends[1] in a list
	start int    // the offset of the name
}

// bases returns the files that a config with the text data extends, which have to be read before it, and whether it
// says nothing else. It leaves out what is not a string, for value to report.
func bases(data []byte) (all []base, alone bool) {
	d := decoder{data: data}
	read := func() {
		if start := d.pos; data[start] == '"' {
			all = append(all, base{d.string(), d.name(), start})
		} else {
			d.skip()
		}
	}

	if d.space(); data[d.pos] != '{' {
		return nil, false
	}

	alone = true

	for _, key := range d.keys {
		switch {
		case key != "extends":
			alone = alone && key == "$schema"
			d.skip()
		case data[d.pos] == '[':
			for range d.items {
				read()
			}
		default:
			read()
		}
	}

	return all, alone && len(all) == 1
}

// problem returns one at an offset, about the value being read. suggestion is what to write
// instead, or "".
func (d *decoder) problem(offset int, suggestion, format string, args ...any) exception.Problem {
	return exception.Problem{
		Path:       Relative(d.wd, d.file),
		Line:       d.line(offset),
		Column:     offset - bytes.LastIndexByte(d.data[:offset], '\n'),
		Key:        strings.Join(d.key, "."),
		Message:    fmt.Sprintf(format, args...),
		Suggestion: suggestion,
	}
}

func (d *decoder) line(offset int) int { return bytes.Count(d.data[:offset], []byte("\n")) + 1 }

// mark keeps the position of the value being read, which has its key or itself at offset.
func (d *decoder) mark(offset int) {
	if d.lines != nil {
		d.lines[strings.Join(d.key, ".")] = Position{File: d.file, Line: d.line(offset)}
	}
}

func (d *decoder) report(offset int, suggestion, format string, args ...any) {
	d.problems = append(d.problems, d.problem(offset, suggestion, format, args...))
}

// value reads the value at pos into v, whose field has tag.
func (d *decoder) value(v reflect.Value, tag reflect.StructTag) {
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		v = v.Elem()
	}

	start, first := d.pos, d.data[d.pos]

	switch kind := v.Kind(); {
	case kind == reflect.Struct && first == '{':
		d.object(v, nil)
	case kind == reflect.Map && v.Type() == reflect.TypeFor[rules.Imports]() && (first == '{' || first == '['):
		v.Set(reflect.ValueOf(d.imports(tag)))
	case kind == reflect.Map && first == '{':
		v.Set(reflect.ValueOf(d.ruleSet()))
	case kind == reflect.Slice && first == '[':
		d.list(v, tag)
	case v.Type() == reflect.TypeFor[rules.Paths]() && first == '"':
		v.Set(reflect.ValueOf(rules.Paths{d.string()}))
	case kind == reflect.String && first == '"':
		d.text(v, tag)
	case kind == reflect.Bool && first == 'f':
		d.skip()
		v.SetBool(v.Type() == reflect.TypeFor[rules.Off]())
	case kind == reflect.Bool && first == 't':
		d.skip()

		if v.Type() == reflect.TypeFor[rules.Off]() {
			d.report(start, "", "%s can only be false: what the config has is on, so delete this key", d.name())
		}

		v.SetBool(true)
	case v.CanInt() || v.CanUint():
		d.integer(v, tag)
	case kind == reflect.Interface: // an item of a list that has numbers or strings, as the rule says
		item := reflect.New(itemType(tag)).Elem()
		d.value(item, tag)
		v.Set(item)
	case v.CanFloat():
		d.skip()

		n, err := strconv.ParseFloat(string(d.data[start:d.pos]), 64)
		if err != nil || n < 0 {
			d.wrongType(start, "", expected(v.Type(), tag))
		}

		v.SetFloat(n)
	default:
		d.skip()
		d.wrongType(start, "", expected(v.Type(), tag))
	}
}

// itemType returns the type of the items of a list with this tag, when that of its field is any.
func itemType(tag reflect.StructTag) reflect.Type {
	if tag.Get("check") == "number" {
		return reflect.TypeFor[float64]()
	}

	return reflect.TypeFor[string]()
}

// wrongType reports the value from start to pos, which is not one of those wanted.
func (d *decoder) wrongType(start int, suggestion, want string) {
	d.report(start, suggestion, "%s must be %s, not %s", d.name(), want, describe(d.data[start:d.pos]))
}

// keys yields the keys of the object at pos and their offsets, each with pos at its value, which
// the caller reads.
func (d *decoder) keys(yield func(start int, key string) bool) {
	var seen []string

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
		d.mark(start)

		if slices.Contains(seen, key) {
			d.report(start, "", "duplicate key %q; keep one of them", key)
			d.skip()
		} else if !yield(start, key) {
			return
		}

		seen = append(seen, key)
		d.key = d.key[:len(d.key)-1]
	}

	d.pos++
}

// object reads the object at pos into the struct v, which has the settings of rule unless it is nil.
func (d *decoder) object(v reflect.Value, rule *rules.RuleMetadata) {
	begin, known := d.pos, len(d.problems)

	for start, key := range d.keys {
		if field, tag := fieldByKey(v.Type(), rule, key); field != nil {
			d.value(v.FieldByIndex(field.Index), tag)
		} else {
			d.unknownKey(start, key, v.Type(), rule)
			d.skip()
		}
	}

	if len(d.problems) > known {
		return
	}

	var (
		one []string // the keys of which one is enough
		has bool     // whether the object has one of them
	)

	for _, field := range fieldsOf(v.Type()) {
		if field.required == "" {
			continue
		}

		switch set := v.FieldByIndex(field.Index).Len() > 0; {
		case field.required == "one":
			one, has = append(one, strconv.Quote(field.key)), has || set
		case !set:
			d.report(begin, "", "%s does nothing without %q", d.name(), field.key)
		}
	}

	if one != nil && !has {
		d.report(begin, "", "%s does nothing without %s", d.name(), oneOf(one))
	}
}

// ruleSet reads the settings of rules, by name.
func (d *decoder) ruleSet() rules.RuleSet {
	set := rules.RuleSet{}

	for start, name := range d.keys {
		if rule := rules.RuleNamed(name); rule != nil {
			set[name] = d.rule(start, rule)
		} else {
			d.unknownRule(start, name)
			d.skip()
		}
	}

	return set
}

// rule reads the settings of a rule, whose name is at start: an object, or only its severity, or
// only its limit.
func (d *decoder) rule(start int, rule *rules.RuleMetadata) *rules.RuleConfig {
	set := new(rules.RuleConfig)
	v, begin, first, known := reflect.ValueOf(set).Elem(), d.pos, d.data[d.pos], len(d.problems)
	// only reads the value as that of one setting.
	only := func(key string) {
		field, tag := fieldByKey(v.Type(), rule, key)
		d.value(v.FieldByIndex(field.Index), tag)
	}

	switch hasLimit := rule.Setting("max") != nil; {
	case first == '{':
		d.object(v, rule)
	case first == '"':
		only("severity")
	case hasLimit && (first == '-' || '0' <= first && first <= '9'):
		only("max")
	default:
		d.skip()

		_, severities := fieldByKey(v.Type(), rule, "severity")
		want := quoted(severities)

		if hasLimit {
			limit, tag := fieldByKey(v.Type(), rule, "max")
			want = append(want, expected(limit.Type.Elem(), tag))
		}

		// What someone who writes a rule as a boolean means.
		suggestion := map[string]string{"true": "warn", "false": rules.SeverityOff}[string(d.data[begin:d.pos])]

		d.wrongType(begin, suggestion, oneOf(append(want, "an object")))
	}

	if set.Severity == rules.SeverityOff {
		set.Severity, set.Off = "", true
	}

	if needs := rule.Needs(); needs != "" {
		field, _ := fieldByKey(v.Type(), rule, needs)

		if _, idle := d.idle[rule.Name]; !isEmpty(v.FieldByIndex(field.Index)) {
			put(&d.chosen, rule.Name, true)
		} else if !idle && !bool(set.Off) && len(d.problems) == known {
			put(&d.idle, rule.Name, d.problem(start, "", "%s does nothing without %q", d.name(), needs))
		}
	}

	return set
}

// put adds to a map that may not be there yet.
func put[V any](m *map[string]V, key string, value V) {
	if *m == nil {
		*m = map[string]V{}
	}

	(*m)[key] = value
}

// isEmpty reports whether a setting is not there, or has nothing in it.
func isEmpty(v reflect.Value) bool { return v.IsZero() || v.Kind() != reflect.Pointer && v.Len() == 0 }

// imports reads a list of import paths, or an object that has a message for each.
func (d *decoder) imports(tag reflect.StructTag) rules.Imports {
	set := rules.Imports{}

	if d.data[d.pos] == '[' {
		var paths []string

		d.list(reflect.ValueOf(&paths).Elem(), tag)

		for _, path := range paths {
			set[path] = ""
		}

		return set
	}

	for start, path := range d.keys {
		var message string

		d.check(start, path, tag)
		d.value(reflect.ValueOf(&message).Elem(), "")
		set[path] = message
	}

	return set
}

// items yields the index of each item of the list at pos, with pos at the item, which the caller reads.
func (d *decoder) items(yield func(i int) bool) {
	last := len(d.key) - 1
	name := d.key[last]
	d.pos++

	for i := 0; ; i++ {
		if d.space(); d.data[d.pos] == ',' {
			d.pos++
			d.space()
		}

		if d.data[d.pos] == ']' {
			break
		}

		d.key[last] = name + "[" + strconv.Itoa(i) + "]"
		d.mark(d.pos)

		if !yield(i) {
			return
		}
	}

	d.key[last] = name
	d.pos++
}

func (d *decoder) list(v reflect.Value, tag reflect.StructTag) {
	v.Set(reflect.MakeSlice(v.Type(), 0, 0))

	for i := range d.items {
		v.Grow(1)
		v.SetLen(i + 1)
		d.value(v.Index(i), tag)
	}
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
			d.report(start, "", "unknown value %q for %s; use %s", s, d.name(), oneOf(quoted(tag)))
		}

		return
	}

	d.check(start, s, tag)
}

// check reports a string at start that is not what the tag of its field asks for.
func (d *decoder) check(start int, s string, tag reflect.StructTag) {
	switch tag.Get("check") {
	case "import":
		if err := rules.ValidateImport(s); err != nil {
			d.report(start, "", "%s: %v", d.name(), err)
		}
	case "glob":
		if err := rules.ValidateGlob(s); err != nil {
			d.report(start, "", "%s: %v", d.name(), err)
		} else if glob, anchored := rules.CompileGlob(s).Anywhere(); d.apart && anchored {
			const why = "it is relative to the folder of this config, and the code is in another"

			d.report(start, glob.String(), "%s: glob %q can match no file: %s; did you mean %q?", d.name(), s, why, glob)
		}

		if d.lines != nil {
			d.lines[d.name()] = Position{d.file, d.line(start), s}
		}
	case "call":
		if _, err := rules.ParseTextArguments(s); err != nil {
			d.report(start, "", "%s: %v", d.name(), err)
		}
	case "text":
		if s == "" {
			d.report(start, "", "%s is empty, which every name has", d.name())
		}
	case "regexp":
		if _, err := regexp.Compile(s); err != nil {
			d.report(start, "", "%s is not a valid regular expression: %v", d.name(), err)
		} else if s == "" {
			d.report(start, "", "%s is empty, which every name matches", d.name())
		}
	}
}

func (d *decoder) integer(v reflect.Value, tag reflect.StructTag) {
	start := d.pos
	d.skip()

	bits := v.Type().Bits()
	if v.CanInt() {
		bits-- // no setting can be negative
	}

	n, err := strconv.ParseUint(string(d.data[start:d.pos]), 10, bits)

	switch {
	case err != nil || n < lowest(tag):
		d.wrongType(start, "", expected(v.Type(), tag))
	case v.CanInt():
		v.SetInt(int64(n))
	default:
		v.SetUint(n)
	}
}

// lowest returns the smallest number a field takes.
func lowest(tag reflect.StructTag) uint64 {
	n, _ := strconv.ParseUint(tag.Get("min"), 10, 64)
	return n
}

// expected describes the values of a type.
func expected(t reflect.Type, tag reflect.StructTag) string {
	switch t.Kind() {
	case reflect.Bool:
		if t == reflect.TypeFor[rules.Off]() {
			return "false"
		}

		return "true or false"
	case reflect.String:
		if tag.Get("enum") != "" {
			return oneOf(quoted(tag))
		}

		return "a string"
	case reflect.Slice:
		switch {
		case t == reflect.TypeFor[rules.Paths]():
			return "a path or a list of paths"
		case t.Elem().Kind() == reflect.Struct:
			return "a list of objects"
		case t.Elem().Kind() == reflect.Interface && itemType(tag).Kind() == reflect.Float64:
			return "a list of numbers"
		default:
			return "a list of strings"
		}
	case reflect.Uint16:
		return fmt.Sprintf("a whole number from %d to 65535", lowest(tag))
	case reflect.Int64:
		return fmt.Sprintf("a whole number, at least %d", lowest(tag))
	case reflect.Float64:
		return "a number, at least 0"
	default:
		if t == reflect.TypeFor[rules.Imports]() {
			return "a list of strings or an object with a message for each"
		}

		return "an object"
	}
}

// quoted returns the values that a field can have, in quotes.
func quoted(tag reflect.StructTag) []string {
	values := strings.Split(tag.Get("enum"), ",")
	for i, value := range values {
		values[i] = strconv.Quote(value)
	}

	return values
}

// oneOf joins values: a, b or c.
func oneOf(values []string) string {
	last := len(values) - 1
	return strings.Join(values[:last], ", ") + " or " + values[last]
}

// maxShown is the length up to which an error repeats a string.
const maxShown = 40

func describe(value []byte) string {
	switch {
	case value[0] == '{':
		return "an object"
	case value[0] == '[':
		return "a list"
	case value[0] == '"' && len(value) > maxShown:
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
