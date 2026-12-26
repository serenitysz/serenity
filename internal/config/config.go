package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/pelletier/go-toml/v2"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

func Read(path string) (*rules.LinterOptions, error) {
	data, err := os.ReadFile(path)

	if err != nil {
		return nil, exception.ConfigError("could not read config file %q: %w", path, err)
	}

	ext := strings.ToLower(filepath.Ext(path))

	if ext == "" {
		return nil, exception.WithHint(
			exception.ConfigError("config file %q has no extension", path),
			"use serenity.json, serenity.yaml, serenity.yml or serenity.toml",
		)
	}

	var cfg rules.LinterOptions

	if err := unmarshalByExt(ext, data, &cfg); err != nil {
		return nil, exception.WithHint(
			exception.ConfigError("could not parse config file %q: %w", path, err),
			"validate it against "+version.DocsURL+"schema.json",
		)
	}

	if ext == ".json" && bytes.Contains(data, legacyUnusedParams) {
		applyLegacyUnusedParams(path, data, &cfg)
	}

	if err := validatePatterns(&cfg); err != nil {
		return nil, exception.WithHint(
			exception.ConfigError("invalid config file %q: %w", path, err),
			"patterns use Go regular expression syntax: https://pkg.go.dev/regexp/syntax",
		)
	}

	if err := validateExcludes(&cfg); err != nil {
		return nil, exception.WithHint(
			exception.ConfigError("invalid config file %q: %w", path, err),
			"exclude patterns are globs such as **/*_test.go or internal/gen/**",
		)
	}

	if cfg.File != nil {
		switch cfg.File.Generated {
		case "", rules.GeneratedSkip, rules.GeneratedLint:
		default:
			return nil, exception.WithHint(
				exception.ConfigError("invalid config file %q: unknown go.generated value %q", path, cfg.File.Generated),
				"use skip or lint",
			)
		}
	}

	if abs, err := filepath.Abs(path); err == nil {
		cfg.Root = filepath.Dir(abs)
	}

	return &cfg, nil
}

// legacyUnusedParams is the misspelled JSON key that unusedParams had. YAML and TOML always
// had the right one.
var legacyUnusedParams = []byte(`"ununsedParams"`)

// applyLegacyUnusedParams keeps a config with the old key working: it warns once and copies
// the rule over, unless the config also has the new key. The text may also be a value, such as
// an exclude pattern, so the key only counts where the rule goes.
func applyLegacyUnusedParams(path string, data []byte, cfg *rules.LinterOptions) {
	var legacy struct {
		Linter struct {
			Rules struct {
				Correctness struct {
					UnusedParams *rules.LinterBaseRule `json:"ununsedParams"`
				} `json:"correctness"`
			} `json:"rules"`
		} `json:"linter"`
	}

	if json.Unmarshal(data, &legacy) != nil || legacy.Linter.Rules.Correctness.UnusedParams == nil {
		return
	}

	render.Warnf("%s: ununsedParams was renamed; use unusedParams instead", path)

	if group := cfg.Linter.Rules.Correctness; group != nil && group.UnusedParams == nil {
		group.UnusedParams = legacy.Linter.Rules.Correctness.UnusedParams
	}
}

func unmarshalByExt(ext string, data []byte, out any) error {
	switch ext {
	case ".json":
		return json.Unmarshal(data, out)

	case ".toml":
		return toml.Unmarshal(data, out)

	case ".yml", ".yaml":
		return yaml.Unmarshal(data, out)

	default:
		return exception.ConfigError(
			"unsupported config format %q; supported formats: .json, .toml, .yaml, .yml",
			ext,
		)
	}
}

// validatePatterns compiles every naming pattern, so a typo fails the run instead of
// silently turning the rule off.
func validatePatterns(cfg *rules.LinterOptions) error {
	naming := cfg.Linter.Rules.Naming
	if naming == nil {
		return nil
	}

	patterns := []struct {
		key  string
		rule *rules.AnyPatternBasedRule
	}{
		{"linter.rules.naming.exportedIdentifiers.pattern", naming.ExportedIdentifiers},
		{"linter.rules.naming.importedIdentifiers.pattern", naming.ImportedIdentifiers},
	}

	for _, p := range patterns {
		if p.rule == nil || p.rule.Pattern == nil {
			continue
		}

		if _, err := regexp.Compile(*p.rule.Pattern); err != nil {
			return fmt.Errorf("%s %q is not a valid regular expression: %w", p.key, *p.rule.Pattern, err)
		}
	}

	return nil
}

// validateExcludes checks every rule's exclude globs, so a malformed one fails the run
// instead of silently matching nothing.
func validateExcludes(cfg *rules.LinterOptions) error {
	groups := reflect.ValueOf(cfg.Linter.Rules)

	for i := range groups.NumField() {
		group := groups.Field(i)
		if group.Kind() != reflect.Pointer || group.IsNil() || group.Elem().Kind() != reflect.Struct {
			continue
		}

		for j := range group.Elem().NumField() {
			rule := group.Elem().Field(j)
			if rule.Kind() != reflect.Pointer || rule.IsNil() || rule.Elem().Kind() != reflect.Struct {
				continue
			}

			exclude := rule.Elem().FieldByName("Exclude")
			if !exclude.IsValid() || exclude.IsNil() {
				continue
			}

			key := "linter.rules." + jsonName(groups.Type().Field(i)) + "." + jsonName(group.Elem().Type().Field(j))

			for _, pattern := range *exclude.Interface().(*[]string) {
				if err := rules.ValidateExclude(pattern); err != nil {
					return fmt.Errorf("%s.exclude: %w", key, err)
				}
			}
		}
	}

	return nil
}

func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return name
}
