package config

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// schema is a JSON Schema: its keywords and their values.
type schema map[string]any

// properties are the schemas of the keys of an object, in the order to write them.
type properties []property

type property struct {
	key   string
	value schema
}

func (p properties) MarshalJSON() ([]byte, error) {
	out := []byte{'{'}

	for i, property := range p {
		if i > 0 {
			out = append(out, ',')
		}

		value, err := json.Marshal(property.value)
		if err != nil {
			return nil, err
		}

		out = append(strconv.AppendQuote(out, property.key), ':')
		out = append(out, value...)
	}

	return append(out, '}'), nil
}

// Schema returns the JSON Schema of a config, which editors complete and check it with.
func Schema() []byte {
	cfg := defaults()
	cfg.Issues.Max = defaultMaxIssues

	root := objectSchema(reflect.ValueOf(cfg).Elem(), nil)
	root["$schema"] = "http://json-schema.org/draft-07/schema#"
	root["title"] = "The config of Serenity, a Go linter"
	root["definitions"] = definitions()
	// What VS Code goes by in a .json file.
	root["allowComments"], root["allowTrailingCommas"] = true, true

	var b bytes.Buffer

	out := json.NewEncoder(&b)
	out.SetIndent("", "  ")
	_ = out.Encode(root) // it only has values that JSON can have

	return b.Bytes()
}

// definitions returns the schemas that others refer to: those of the settings that every rule has,
// of a rule without other ones, and of all rules.
func definitions() properties {
	setting := func(key string) property {
		field, tag := fieldByKey(reflect.TypeFor[rules.RuleConfig](), nil, key)
		return property{key, valueSchema(reflect.Zero(field.Type), tag)}
	}

	var all properties

	for _, name := range rules.LintRules() {
		rule := rules.RuleNamed(name)
		value := schema{"description": rule.Summary + "\n" + version.RuleDocsURL(name)}

		if len(rule.Settings) == 0 {
			value["$ref"] = "#/definitions/rule"
		} else {
			value["anyOf"] = ruleForms(rule)
		}

		all = append(all, property{name, value})
	}

	return properties{
		setting("severity"),
		setting("fix"),
		{"rule", schema{"anyOf": ruleForms(&rules.RuleMetadata{})}},
		{"rules", schema{"type": "object", "properties": all, "additionalProperties": false}},
	}
}

// ruleForms returns the schemas of what a rule can be in the config: a severity, an object or, for
// one with a limit, a number.
func ruleForms(rule *rules.RuleMetadata) []schema {
	object := objectSchema(reflect.ValueOf(rule.Defaults), rule)
	forms := []schema{{"$ref": "#/definitions/severity"}, object}

	for _, setting := range object["properties"].(properties) {
		if setting.key == "max" {
			forms = append(forms, setting.value)
		}
	}

	return forms
}

// objectSchema returns the schema of an object that sets the fields of v, which has their defaults.
// With a rule, they are its settings.
func objectSchema(v reflect.Value, rule *rules.RuleMetadata) schema {
	var (
		keys     properties
		required []string
		one      []schema // those that have one of the keys of which one is enough
	)

	for _, field := range fieldsOf(v.Type()) {
		key := field.key

		field, tag := fieldByKey(v.Type(), rule, key)
		if field == nil {
			continue
		}

		value := valueSchema(v.FieldByIndex(field.Index), tag)

		switch {
		case rule != nil && (key == "severity" || key == "fix"):
			value = schema{"$ref": "#/definitions/" + key}
		case value["description"] == nil:
			value["description"] = rule.Setting(key).Summary
		}

		keys = append(keys, property{key, value})

		switch field.required {
		case "true":
			required = append(required, key)
		case "one":
			one = append(one, schema{"required": []string{key}})
		}
	}

	object := schema{"type": "object", "properties": keys, "additionalProperties": false}
	if required != nil {
		object["required"] = required
	}

	if one != nil {
		object["anyOf"] = one
	}

	return object
}

// valueSchema returns the schema of a field with tag, whose default is v.
func valueSchema(v reflect.Value, tag reflect.StructTag) schema {
	value, required := schema{}, tag.Get("required") != ""

	switch v.Kind() {
	case reflect.Struct:
		value = objectSchema(v, nil)
	case reflect.Map:
		value["$ref"] = "#/definitions/rules"

		if v.Type() == reflect.TypeFor[rules.Imports]() {
			value = importsSchema()
		} else if required {
			value["minProperties"] = 1
		}
	case reflect.Slice:
		value = listSchema(v.Type(), tag)
	case reflect.Bool:
		if v.Type() == reflect.TypeFor[rules.Off]() {
			value["const"] = false
		} else {
			value["type"] = "boolean"
		}
	case reflect.Interface:
		return valueSchema(reflect.Zero(itemType(tag)), tag)
	case reflect.String:
		value = stringSchema(v.String(), tag)
	case reflect.Float64:
		value["type"], value["minimum"] = "number", 0
	case reflect.Pointer:
		if v.IsNil() {
			value = valueSchema(reflect.New(v.Type().Elem()).Elem(), tag)
			delete(value, "default")
		} else {
			value = valueSchema(v.Elem(), tag)
		}
	default:
		value["type"], value["minimum"], value["default"] = "integer", lowest(tag), v.Interface()

		if v.Kind() == reflect.Uint16 {
			value["maximum"] = math.MaxUint16
		}
	}

	if doc := tag.Get("doc"); doc != "" {
		value["description"] = doc
	}

	return value
}

func listSchema(t reflect.Type, tag reflect.StructTag) schema {
	if t == reflect.TypeFor[rules.Paths]() {
		path := schema{"type": "string", "minLength": 1}
		return schema{"anyOf": []schema{path, {"type": "array", "items": path}}}
	}

	items := valueSchema(reflect.Zero(t.Elem()), tag)
	delete(items, "description")

	value := schema{"type": "array", "items": items}
	if tag.Get("required") != "" {
		value["minItems"] = 1
	}

	return value
}

// importsSchema returns the schema of the packages that are not allowed: a list, or an object with what to
// say about each one.
func importsSchema() schema {
	return schema{"anyOf": []schema{
		{"type": "array", "items": schema{"type": "string", "minLength": 1}},
		{"type": "object", "additionalProperties": schema{"type": "string"}},
	}}
}

func stringSchema(def string, tag reflect.StructTag) schema {
	value := schema{"type": "string"}

	if enum := tag.Get("enum"); enum != "" {
		value["enum"] = strings.Split(enum, ",")
	} else if tag.Get("check") != "" {
		value["minLength"] = 1
	}

	if def != "" {
		value["default"] = def
	}

	return value
}
