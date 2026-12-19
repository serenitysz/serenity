package check

import (
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

func loadConfig(path string) (*rules.LinterOptions, error) {
	explicit := path != ""

	if path == "" {
		p, err := config.SearchConfigPath()

		if err != nil {
			return nil, err
		}

		path = p
	}

	cfg := config.GenDefaultConfig(new(bool))

	if path == "" {
		config.ApplyRecommended(cfg)

		return cfg, nil
	}

	exists, err := config.Exists(path)

	if err != nil {
		return nil, err
	}

	if !exists && explicit {
		return nil, exception.WithHint(
			exception.ConfigError("config file %q does not exist", path),
			"run serenity init to create one, or drop --config to use the recommended preset",
		)
	}

	if exists {
		loaded, err := config.Read(path)

		if err != nil {
			return nil, err
		}

		cfg = loaded
	}

	config.ApplyRecommended(cfg)

	return cfg, nil
}
