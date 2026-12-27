package cmd

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/prompts"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/spf13/cobra"
)

// initOptions are the flags of serenity init.
type initOptions struct {
	preset, output     string
	force, interactive bool
}

func newInitCmd() *cobra.Command {
	var opts initOptions

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a config file",
		Long: `Create a config file, with the rules of a preset:

  recommended  what most projects want
  strict       every rule, as an error
  none         no rule, to turn on one by one`,
		Example: `  serenity init
  serenity init --preset strict
  serenity init -o services/api/serenity.jsonc`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.interactive {
				noColor, _ := cmd.Flags().GetBool("no-color")
				if ok, err := opts.ask(noColor); err != nil || !ok {
					return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
				}
			}

			return opts.create()
		},
	}

	cmd.Flags().StringVar(&opts.preset, "preset", config.Recommended, "Rules to start from: recommended, strict or none")
	cmd.Flags().StringVarP(&opts.output, "output", "o", "serenity.json", "File to create")
	cmd.Flags().BoolVar(&opts.force, "force", false, "Overwrite the file if there is one")
	cmd.Flags().BoolVarP(&opts.interactive, "interactive", "i", false, "Ask for the file and the preset")

	return cmd
}

func init() {
	rootCmd.AddCommand(newInitCmd())
}

// ask sets the options to what the user answers, and reports whether to go on.
func (o *initOptions) ask(noColor bool) (bool, error) {
	var err error

	if o.output, err = prompts.Input("Which file?", o.output, noColor); err != nil {
		return false, exception.InternalError("could not read the config path: %w", err)
	}

	if o.preset, err = prompts.Input("Which preset: recommended, strict or none?", o.preset, noColor); err != nil {
		return false, exception.InternalError("could not read the preset: %w", err)
	}

	if exists, err := config.Exists(o.output); err != nil || !exists || o.force {
		return err == nil, err
	}

	if o.force, err = prompts.Confirm("Overwrite "+o.output+"?", noColor); err != nil {
		return false, exception.InternalError("could not confirm whether to overwrite %q: %w", o.output, err)
	}

	return o.force, nil
}

func (o *initOptions) create() error {
	if presets := []string{config.Recommended, config.Strict, "none"}; !slices.Contains(presets, o.preset) {
		return exception.WithHint(exception.CommandError("unknown preset %q", o.preset), suggest.Hint(o.preset, presets...))
	}

	if err := config.CheckFormat(o.output); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if exists, err := config.Exists(o.output); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	} else if exists && !o.force {
		return exception.WithHint(exception.CommandError("%s already exists", o.output), "add --force to overwrite it")
	}

	if other, err := config.OtherInDir(o.output); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	} else if other != "" {
		return exception.WithHint(
			exception.CommandError("there is already a config, %s, and a folder can only have one", other), "delete it first",
		)
	}

	if err := config.Create(o.output, o.preset); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	flag := ""
	if filepath.Dir(o.output) != "." || !config.IsConfigFile(o.output) {
		flag = " -c " + o.output // no search from here finds it
	}

	s := render.Stdout
	s.Done("created %s with the preset %s", o.output, s.Paint(o.preset, render.Bold))
	fmt.Fprintln(s)
	s.Command("check", "serenity check"+flag+" ./...")
	s.Command("config", "serenity config"+flag)
	s.Command("rules", "serenity explain")

	return nil
}
