package cmd

import (
	"fmt"
	"slices"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/prompts"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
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
		Use:     "init",
		Short:   "Create a config file",
		GroupID: configGroup,
		Long: `Create a config file, with the rules of a preset:

  recommended  what most projects want
  strict       also bugs, simpler code and names, as errors
  all          also limits, comments and style, as errors
  none         no rule, to turn on one by one`,
		Example: `  serenity init
  serenity init --preset strict
  serenity init -o services/api/serenity.jsonc`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.interactive {
				noColor, _ := cmd.Flags().GetBool("no-color")
				if ok, err := opts.ask(noColor); err != nil || !ok {
					return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
				}
			}

			return opts.create()
		},
	}

	cmd.Flags().StringVar(&opts.preset, "preset", rules.Recommended,
		"Start from the rules of a `preset`: recommended (default), strict, all or none")
	cmd.Flags().StringVarP(&opts.output, "output", "o", "serenity.json", "Create this `file` (default serenity.json)")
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

	if o.preset, err = prompts.Input("Which preset: recommended, strict, all or none?", o.preset, noColor); err != nil {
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
	if presets := append(rules.Presets(), config.NoPreset); !slices.Contains(presets, o.preset) {
		return exception.WithHint(exception.CommandError("unknown preset %q", o.preset), suggest.Hint(o.preset, presets...))
	}

	if err := config.Create(o.output, config.New(o.preset), o.force); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	s, flag := render.Stdout, config.Flag(o.output)
	s.Done("created %s with the preset %s", o.output, s.Paint(o.preset, render.Bold))
	fmt.Fprintln(s)
	s.Command("check", "serenity check"+flag+" ./...")
	s.Command("config", "serenity config"+flag)
	s.Command("rules", "serenity explain")

	return nil
}
