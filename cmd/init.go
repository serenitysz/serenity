package cmd

import (
	"cmp"
	"fmt"
	"path/filepath"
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
	// extends is the config that the new one goes on top of, by its path from there. Without it, that is the
	// preset.
	extends string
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
  none         no rule, to turn on one by one

In a folder below another config of the repository, the new one
extends it, unless there is a --preset.`,
		Example: `  serenity init
  serenity init --preset strict
  serenity init -o services/api/serenity.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.interactive {
				noColor, _ := cmd.Flags().GetBool("no-color")
				if ok, err := opts.ask(noColor); err != nil || !ok {
					return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
				}
			} else if err := opts.start(); err != nil {
				return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
			}

			return opts.create()
		},
	}

	cmd.Flags().StringVar(&opts.preset, "preset", "",
		"Start from the rules of a `preset`: recommended (default), strict, all or none")
	cmd.Flags().StringVarP(&opts.output, "output", "o", "serenity.json", "Create this `file` (default serenity.json)")
	cmd.Flags().BoolVar(&opts.force, "force", false, "Overwrite the file if there is one")
	cmd.Flags().BoolVarP(&opts.interactive, "interactive", "i", false, "Ask for the file and the preset")

	return cmd
}

func init() {
	rootCmd.AddCommand(newInitCmd())
}

// presets are the values of --preset.
func presets() []string { return append(rules.Presets(), config.NoPreset) }

// start chooses what the config starts from, unless --preset says it.
func (o *initOptions) start() error {
	if o.preset != "" {
		return nil
	}

	folder, err := filepath.Abs(filepath.Dir(o.output))
	if err != nil {
		return exception.InternalError("could not resolve %q: %w", o.output, err)
	}

	above, err := config.Above(folder)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if path, err := filepath.Rel(folder, above); above != "" && err == nil {
		o.extends = filepath.ToSlash(path)
	} else {
		o.preset = rules.Recommended
	}

	return nil
}

// ask sets the options to what the user answers, and reports whether to go on.
func (o *initOptions) ask(noColor bool) (bool, error) {
	var err error

	if o.output, err = prompts.Input("Which file?", o.output, noColor); err != nil {
		return false, err
	}

	if err := o.start(); err != nil {
		return false, err
	}

	question := "Which preset: recommended, strict, all or none?"
	if o.extends != "" {
		question = "Which config to extend, or which preset: recommended, strict, all or none?"
	}

	from, err := prompts.Input(question, cmp.Or(o.extends, o.preset), noColor)
	if err != nil {
		return false, err
	}

	if o.extends != "" && !slices.Contains(presets(), from) {
		o.extends = from
	} else {
		o.preset, o.extends = from, ""
	}

	if exists, err := config.Exists(o.output); err != nil || !exists || o.force {
		return err == nil, err
	}

	o.force, err = prompts.Confirm("Overwrite "+o.output+"?", noColor)

	return o.force, err
}

func (o *initOptions) create() error {
	s, data, about := render.Stdout, config.New(o.preset), " with the preset "+render.Stdout.Paint(o.preset, render.Bold)

	if o.extends != "" {
		data, about = config.NewOnTop(o.extends), ", which extends "+s.Paint(o.extends, render.Bold)

		if _, err := config.Parse(o.output, data); err != nil {
			return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
		}
	} else if !slices.Contains(presets(), o.preset) {
		return exception.WithHint(exception.CommandError("unknown preset %q", o.preset), suggest.Hint(o.preset, presets()...))
	}

	if err := config.Create(o.output, data, o.force); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	flag := config.Flag(o.output)
	s.Done("created %s%s", o.output, about)
	fmt.Fprintln(s)
	s.Command("check", "serenity check"+flag+" ./...")
	s.Command("config", "serenity config"+flag)
	s.Command("rules", "serenity explain")

	return nil
}
