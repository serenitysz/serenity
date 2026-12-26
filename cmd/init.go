package cmd

import (
	"path/filepath"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/prompts"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/spf13/cobra"
)

var (
	interactive bool
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new Serenity project by creating a serenity config file",
	RunE: func(cmd *cobra.Command, args []string) error {
		if interactive {
			noColor, err := cmd.Flags().GetBool("no-color")

			if err != nil {
				return exception.InternalError("could not read --no-color: %w", err)
			}

			return createSerenityInteractive(noColor)
		}

		return createSerenity()
	},
}

func init() {
	initCmd.Flags().BoolVarP(&interactive, "interactive", "i", false, "Use an interactive mode to init Serenity project")

	rootCmd.AddCommand(initCmd)
}

func createSerenity() error {
	path := "serenity.json"

	existing, err := config.InDir(".")
	if err != nil {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	if existing != "" {
		return exception.CommandError("config file %q already exists", existing)
	}

	autofix := false
	cfg := config.GenDefaultConfig(&autofix)

	return createConfig(path, cfg)
}

func createSerenityInteractive(noColor bool) error {
	path, err := prompts.Input("Config file path (.json or .jsonc)", "serenity.json", noColor)
	if err != nil {
		return exception.InternalError("could not read the config path: %w", err)
	}

	if err := config.CheckFormat(path); err != nil {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	if ok, err := confirmPath(path, noColor); err != nil || !ok {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	strict, err := prompts.Confirm("Enable strict preset?", noColor)

	if err != nil {
		return exception.InternalError("could not read the strict preset option: %w", err)
	}

	autofix, err := prompts.Confirm("Enable autofix when possible?", noColor)

	if err != nil {
		return exception.InternalError("could not read the autofix option: %w", err)
	}

	cfg := config.GenDefaultConfig(&autofix)

	if strict {
		cfg = config.GenStrictDefaultConfig(&autofix)
	}

	return createConfig(path, cfg)
}

// confirmPath reports whether to write the config to path, asking before it overwrites one. A
// second config next to another would leave the folder with two, which no command accepts.
func confirmPath(path string, noColor bool) (bool, error) {
	existing, err := config.InDir(filepath.Dir(path))
	if err != nil {
		return false, err
	}

	if existing != "" && filepath.Base(existing) != filepath.Base(path) {
		return false, exception.CommandError("config file %q already exists", existing)
	}

	ok, err := config.Exists(path)
	if err != nil || !ok {
		return err == nil, err
	}

	overwrite, err := prompts.Confirm("Config already exists. Overwrite?", noColor)
	if err != nil {
		return false, exception.InternalError("could not confirm whether to overwrite %q: %w", path, err)
	}

	return overwrite, nil
}

func createConfig(path string, cfg *rules.LinterOptions) error {
	render.Infof("creating config file at %s", path)

	if err := config.CreateConfigFile(cfg, path); err != nil {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	render.Successf("config file created at %s", path)

	return nil
}
