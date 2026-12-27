package check

import (
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// LoadConfig returns the config at path, or else the one that a search finds. Without a file it is
// the default one.
func LoadConfig(path string) (*rules.Config, error) {
	path, err := FindConfig(path)
	if err != nil {
		return nil, err
	}

	if path == "" {
		return config.Default(), nil
	}

	return config.Read(path)
}

// FindConfig returns path when there is a file, and an error when there is none. With "" it returns
// the config that a search finds, or "".
func FindConfig(path string) (string, error) {
	if path == "" {
		return config.SearchConfigPath()
	}

	exists, err := config.Exists(path)
	if err != nil {
		return "", err
	}

	if !exists {
		return "", exception.WithHint(
			exception.ConfigError("config file %q does not exist", path),
			"run serenity init to create one, or drop --config to use the recommended preset",
		)
	}

	return path, nil
}

// FindRule returns what is known of the rule with a name, or an error with the one that it most
// likely stands for.
func FindRule(name string) (*rules.RuleMetadata, error) {
	for id := range uint16(rules.RuleIDLimit()) {
		if rule, ok := rules.GetMetadata(id); ok && rule.Name == name {
			return rule, nil
		}
	}

	hint := "serenity explain lists the rules"
	if closest := rules.ClosestRule(name); closest != "" {
		hint = "did you mean " + closest + "?"
	}

	return nil, exception.WithHint(exception.CommandError("unknown rule %q", name), hint)
}
