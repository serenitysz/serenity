package check

import (
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// LoadConfig returns the config at path, or else the one that a search finds. Without a file it is
// the default one.
func LoadConfig(path string) (*rules.Config, error) {
	if path == "" {
		found, err := config.SearchConfigPath()
		if err != nil {
			return nil, err
		}

		path = found
	} else if exists, err := config.Exists(path); err != nil {
		return nil, err
	} else if !exists {
		return nil, exception.WithHint(
			exception.ConfigError("config file %q does not exist", path),
			"run serenity init to create one, or drop --config to use the recommended preset",
		)
	}

	if path == "" {
		return config.Default(), nil
	}

	return config.Read(path)
}
