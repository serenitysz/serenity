package config

import (
	"bytes"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// The schema that the documentation serves is in the repository, where each tag has its own.
// go test ./internal/config -update rewrites it.
var update = flag.Bool("update", false, "rewrite schema.json")

func TestSchemaFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "schema.json")

	if *update {
		if err := os.WriteFile(path, Schema(), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := os.ReadFile(path)
	got = bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")) // as git writes it on Windows

	if err != nil || !bytes.Equal(got, Schema()) {
		t.Errorf("schema.json is out of date (%v): run go test ./internal/config -update", err)
	}
}

// The schema accepts every config that Serenity reads: an error in the editor would be a lie.
func TestSchemaAgreesWithRead(t *testing.T) {
	t.Parallel()

	var root map[string]any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}

	accepts := func(src []byte) bool {
		var config any

		blankComments(src)

		if err := json.Unmarshal(src, &config); err != nil {
			t.Fatalf("%s: %v", src, err)
		}

		return validator{t, root}.accepts(root, config)
	}

	for _, file := range []string{"serenity.json", ".github/ci/corpus.json", "bench/config.json", "bench/same-rules/serenity.json", "bench/all-rules/serenity.json"} {
		if src, err := os.ReadFile(filepath.Join("..", "..", file)); err != nil || !accepts(src) {
			t.Errorf("the schema does not accept %s (%v)", file, err)
		}
	}

	for _, name := range rules.LintRules() {
		takes := func(key string) bool { return rules.RuleNamed(name).Setting(key) != nil }
		numbers := takes("allow") && rules.RuleNamed(name).Setting("allow").Values.Get("check") == "number"
		choices := takes("allow") && rules.RuleNamed(name).Setting("allow").Values.Get("enum") != ""
		styles := func(style string) bool {
			setting := rules.RuleNamed(name).Setting("style")
			return setting != nil && slices.Contains(strings.Split(setting.Values.Get("enum"), ","), style)
		}

		for value, want := range map[string]bool{
			`"error"`: true, `"off"`: true, `{}`: true, `{"use":false,"severity":"off","fix":"safe"}`: true,
			`3`: takes("max"), `{"max":3}`: takes("max"), `{"pattern":"a"}`: takes("pattern"), `{"packages":["log"]}`: takes("packages"),
			`{"packages":{"log/...":"use log/slog","b":""}}`: takes("packages"),
			`{"allow":[]}`: takes("allow"), `{"allow":[2,0.5]}`: numbers, `{"allow":["a"]}`: takes("allow") && !numbers && !choices,
			`{"keepScope":true}`: takes("keepScope"), `{"keepScope":false}`: takes("keepScope"),
			`{"min":3}`: takes("min"), `{"allowIn":["a"]}`: takes("allowIn"), `{"skip":["comments"]}`: takes("skip"),
			`{"min":0}`: false, `{"allowIn":[1]}`: false, `{"allowIn":""}`: false, `{"skip":["a"]}`: false,
			`{"style":"make"}`: styles("make"), `{"style":"nil"}`: styles("nil"), `{"style":"full"}`: styles("full"),
			`{"characters":["é"]}`: takes("characters"), `{"characters":[""]}`: false, `{"characters":"é"}`: false,
			`{"patterns":[{"in":"fmt.Errorf[0]","pattern":"a"}]}`:          takes("patterns"),
			`{"patterns":[{"in":"a, b","not":"a","message":"b"}]}`:         takes("patterns"),
			`{"patterns":[{"in":"a","not":"a","pattern":"b"},{"in":"a"}]}`: false,
			`{"patterns":[{"not":"a"}]}`:                                   false, `{"patterns":[{"in":"","not":"a"}]}`: false, `{"patterns":["a"]}`: false,
			`{"style":""}`: false, `{"style":"any"}`: false, `{"style":["make"]}`: false,
			`{"tabWidth":4}`: takes("tabWidth"), `{"deny":["a"]}`: takes("deny"), `{"functions":["a.B"]}`: takes("functions"),
			`{"packages":"log"}`: false, `{"packages":[1]}`: false, `{"packages":{"log":1}}`: false,
			`{"allow":2}`: false, `{"allow":[2,"a"]}`: false, `{"allow":[-2]}`: false, `{"allow":[{}]}`: false, `{"keepScope":1}`: false,
			`{"tabWidth":0}`: false, `{"deny":"a"}`: false, `{"functions":{}}`: false,
			`"loud"`: false, `true`: false, `0`: false, `{"use":true}`: false, `{"max":0}`: false, `{"pattern":""}`: false,
		} {
			for _, src := range []string{
				`{"linter":{"rules":{"` + name + `":` + value + `}}}`,
				`{"linter":{"overrides":[{"files":["a"],"rules":{"` + name + `":` + value + `}}]}}`,
			} {
				if got := accepts([]byte(src)); got != want {
					t.Errorf("%s: the schema accepts it: %v, want %v", src, got, want)
				}
			}
		}
	}

	for src, want := range map[string]bool{
		`{}`: true, `{"$schema":"x","linter":{},"files":{},"issues":{},"cache":{}}`: true,
		`{"files":{"use":false,"exclude":["a"],"maxSize":0,"generated":"lint"},"issues":{"max":0,"failOn":"never"},"cache":{"use":false}}`: true,
		`{"rules":{}}`: false, `{"linter":{"preset":"lax"}}`: false, `{"linter":{"rules":{"gosec":"warn"}}}`: false,
		`{"linter":{"overrides":[{"files":["a"]}]}}`: false, `{"linter":{"overrides":[{"files":[],"rules":{"use-const":"off"}}]}}`: false,
		`{"linter":{"overrides":[{"files":["a"],"rules":{}}]}}`: false, `{"files":{"exclude":"a"}}`: false, `{"files":{"exclude":[1]}}`: false,
		`{"linter":{"rules":{"no-identical-branches":{"allow":["default"]}}}}`: true,
		`{"files":{"maxSize":1.5}}`: false, `{"issues":{"max":65536}}`: false, `{"linter":null}`: false, `[]`: false,
	} {
		if got := accepts([]byte(src)); got != want {
			t.Errorf("%s: the schema accepts it: %v, want %v", src, got, want)
		}

		if got := len(decode("a", []byte(src), base(), nil)) == 0; got != want {
			t.Errorf("%s: Serenity reads it: %v, want %v", src, got, want)
		}
	}
}

// validator checks values with the keywords that Schema uses.
type validator struct {
	t    *testing.T
	root map[string]any
}

func (v validator) accepts(schema map[string]any, value any) bool {
	object, isObject := value.(map[string]any)
	list, isList := value.([]any)
	number, isNumber := value.(float64)
	text, isText := value.(string)

	for keyword, want := range schema {
		ok := true

		switch keyword {
		case "$ref":
			name := strings.TrimPrefix(want.(string), "#/definitions/")
			ok = v.accepts(v.root["definitions"].(map[string]any)[name].(map[string]any), value)
		case "anyOf":
			ok = slices.ContainsFunc(want.([]any), func(form any) bool { return v.accepts(form.(map[string]any), value) })
		case "type":
			ok = map[any]bool{
				"object": isObject, "array": isList, "string": isText, "integer": isNumber && number == float64(int64(number)), "number": isNumber,
				"boolean": value == true || value == false,
			}[want]
		case "enum":
			ok = slices.Contains(want.([]any), value)
		case "const":
			ok = value == want
		case "required":
			ok = !slices.ContainsFunc(want.([]any), func(key any) bool { return object[key.(string)] == nil })
		case "properties": // no object has others
			for key, item := range object {
				property, known := want.(map[string]any)[key].(map[string]any)
				ok = ok && known && v.accepts(property, item)
			}
		case "additionalProperties": // false goes with properties
			if item, isSchema := want.(map[string]any); isSchema {
				ok = !slices.ContainsFunc(slices.Collect(maps.Values(object)), func(value any) bool { return !v.accepts(item, value) })
			}
		case "items":
			for _, item := range list {
				ok = ok && v.accepts(want.(map[string]any), item)
			}
		case "minItems", "minProperties", "minLength":
			ok = max(len(list), len(object), len(text)) >= int(want.(float64))
		case "minimum":
			ok = number >= want.(float64)
		case "maximum":
			ok = number <= want.(float64)
		case "$schema", "title", "definitions", "description", "default", "allowComments", "allowTrailingCommas":
		default:
			v.t.Errorf("the schema has a keyword %q", keyword)
		}

		if !ok {
			return false
		}
	}

	return true
}

// Editors show the description of each key, and the documentation has a table of them.
func TestSchemaDescribesEveryKey(t *testing.T) {
	t.Parallel()

	var walk func(path string, value any)

	walk = func(path string, value any) {
		switch value := value.(type) {
		case []any:
			for _, item := range value {
				walk(path, item)
			}
		case map[string]any:
			for keyword, item := range value {
				properties, _ := item.(map[string]any)
				if keyword != "properties" {
					walk(path, item)
					continue
				}

				for key, property := range properties {
					schema := property.(map[string]any)
					if doc, _ := schema["description"].(string); !strings.Contains(doc, ".") && schema["$ref"] == nil {
						t.Errorf("%s.%s has no description: %v", path, key, schema)
					}

					walk(path+"."+key, property)
				}
			}
		}
	}

	var root any
	if err := json.Unmarshal(Schema(), &root); err != nil {
		t.Fatal(err)
	}

	walk("", root)
}
