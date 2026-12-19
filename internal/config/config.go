package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/pelletier/go-toml/v2"
	"github.com/serenitysz/serenity/internal/exception"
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
		return nil, exception.WithHint(exception.ConfigError("config file %q has no extension", path), "use serenity.json, serenity.yaml, serenity.yml or serenity.toml")
	}

	var cfg rules.LinterOptions

	if err := unmarshalByExt(ext, data, &cfg); err != nil {
		return nil, exception.WithHint(
			exception.ConfigError("could not parse config file %q: %w", path, err),
			"validate it against "+version.DocsURL+"schema.json",
		)
	}

	return &cfg, nil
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
