package check

import (
	"path/filepath"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// LoadConfig returns the config at path, or else the one that a search finds. Without a file it is the default
// one. The reader is for the configs of other folders. It is nil when path, or the environment, has the one for
// all the code.
func LoadConfig(path string) (*rules.Config, *config.Reader, error) {
	file, err := FindConfig(path)
	if err != nil {
		return nil, nil, err
	}

	cfg, configs := config.Default(), config.NewReader()

	if file != "" {
		if cfg, err = configs.Read(file); err != nil {
			return nil, nil, err
		}
	}

	if path != "" || config.IsInEnv() {
		configs = nil
	}

	return cfg, configs, nil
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

	if config.IsFolder(path) {
		return "", exception.WithHint(
			exception.ConfigError("config file %q is a folder", path),
			"pass the file in it, such as "+filepath.ToSlash(filepath.Join(path, "serenity.json")),
		)
	}

	if !exists {
		return "", exception.WithHint(
			exception.ConfigError("config file %q does not exist", path),
			"run serenity init to create one, or drop --config to use the recommended preset",
		)
	}

	return path, nil
}

// FindRule returns the ID of the rule with a name, or an error with the one that it most likely
// stands for.
func FindRule(name string) (uint16, error) {
	for id := range uint16(rules.RuleIDLimit()) {
		if rule, ok := rules.GetMetadata(id); ok && rule.Name == name {
			return id, nil
		}
	}

	hint := "serenity explain lists the rules"
	if closest := rules.ClosestRule(name); closest != "" {
		hint = "did you mean " + closest + "?"
	}

	return 0, exception.WithHint(exception.CommandError("unknown rule %q", name), hint)
}
