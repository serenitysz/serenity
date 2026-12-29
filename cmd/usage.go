package cmd

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// refuseEmpty returns an error for an empty argument, and for an empty value of a flag. Both are nearly always a
// variable that is not set, and the default in their place would do something else than what was asked for.
func refuseEmpty(cmd *cobra.Command, args []string) error {
	var empty string

	if slices.Contains(args, "") && !cmd.DisableFlagParsing { // or else a shell asks what can come next
		empty = "an argument"
	}

	cmd.Flags().Visit(func(flag *pflag.Flag) {
		values := []string{flag.Value.String()}
		if list, ok := flag.Value.(pflag.SliceValue); ok {
			values = list.GetSlice()
		}

		if len(values) == 0 || slices.Contains(values, "") {
			empty = "--" + flag.Name
		}
	})

	if empty == "" {
		return nil
	}

	return exception.WithHint(
		exception.CommandError("%s is empty", empty),
		"a variable that is not set gives an empty one",
	)
}

// usageError turns an error that cobra found in the command line into one of ours, with what
// the user most likely meant.
func usageError(cmd *cobra.Command, err error) error {
	if exception.Hint(err) != "" {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	var (
		unknown *pflag.NotExistError
		invalid *pflag.InvalidValueError
	)

	switch {
	case errors.As(err, &unknown):
		return unknownFlagError(cmd, unknown)
	case errors.As(err, &invalid):
		flag := invalid.GetFlag()

		return exception.WithHint(
			exception.CommandError("--%s takes %s, not %q", flag.Name, valueOf(flag), invalid.GetValue()),
			helpHint(cmd),
		)
	}

	if rest, ok := strings.CutPrefix(err.Error(), "unknown command "); ok {
		if quoted, qerr := strconv.QuotedPrefix(rest); qerr == nil {
			name, _ := strconv.Unquote(quoted)

			return unknownCommandError(cmd, name)
		}
	}

	return exception.WithHint(exception.CommandError("%w", err), helpHint(cmd))
}

func unknownFlagError(cmd *cobra.Command, unknown *pflag.NotExistError) error {
	name := unknown.GetSpecifiedName()
	if unknown.GetSpecifiedShortnames() != "" {
		return exception.WithHint(exception.CommandError("unknown flag -%s", name), helpHint(cmd))
	}

	hint := helpHint(cmd)

	if closest := suggest.Closest(name, flagNames(cmd)); closest != "" {
		hint = "did you mean --" + closest + "?"
	} else if check, _, err := rootCmd.Find([]string{"check"}); err == nil && !cmd.HasParent() {
		// serenity --write ./...: the flags of check without check.
		if closest := suggest.Closest(name, flagNames(check)); closest != "" {
			hint = "did you mean " + check.CommandPath() + " --" + closest + "?"
		}
	}

	return exception.WithHint(exception.CommandError("unknown flag --%s", name), hint)
}

func unknownCommandError(cmd *cobra.Command, name string) error {
	if !cmd.HasSubCommands() {
		return exception.WithHint(
			exception.CommandError("%s takes no arguments, not %q", cmd.CommandPath(), name),
			helpHint(cmd),
		)
	}

	names := commandNames(cmd)
	hint := "the commands are " + strings.Join(names, ", ")

	if closest := suggest.Closest(name, names); closest != "" {
		hint = "did you mean " + cmd.CommandPath() + " " + closest + "?"
	} else if cmd.Flag(name) != nil {
		hint = "did you mean " + cmd.CommandPath() + " --" + name + "?"
	} else if !cmd.HasParent() && isPath(name) {
		hint = "did you mean " + cmd.CommandPath() + " check " + render.Quote(name) + "?"
	}

	return exception.WithHint(exception.CommandError("unknown command %q for %s", name, cmd.CommandPath()), hint)
}

func commandNames(cmd *cobra.Command) (names []string) {
	for _, sub := range cmd.Commands() {
		if sub.IsAvailableCommand() {
			names = append(names, sub.Name())
		}
	}

	return names
}

// isPath reports whether an argument looks like something to check.
func isPath(arg string) bool {
	if strings.ContainsAny(arg, `/\.`) {
		return true
	}

	_, err := os.Stat(arg)

	return err == nil
}

func flagNames(cmd *cobra.Command) []string {
	var names []string

	add := func(flag *pflag.Flag) {
		if !flag.Hidden {
			names = append(names, flag.Name)
		}
	}

	cmd.LocalFlags().VisitAll(add)
	cmd.InheritedFlags().VisitAll(add)

	return names
}

// valueOf describes the values a flag takes.
func valueOf(flag *pflag.Flag) string {
	switch flag.Value.Type() {
	case "uint16":
		return "a whole number from 0 to 65535"
	case "uint64":
		return "a whole number"
	case "bool":
		return "true or false"
	default:
		return "a " + flag.Value.Type()
	}
}

func helpHint(cmd *cobra.Command) string { return "run " + cmd.CommandPath() + " --help" }

// atMostOne accepts one argument, or none.
func atMostOne(cmd *cobra.Command, args []string) error {
	if len(args) > 1 {
		return exception.CommandError("%s takes one argument, not %d", cmd.CommandPath(), len(args))
	}

	return nil
}

// typed returns the command as it was typed, for the ones that a command proposes.
func typed() string {
	command := "serenity"
	for _, arg := range os.Args[1:] {
		command += " " + render.Quote(arg)
	}

	return command
}

// formatValues returns the values of -f and --format in the command line. The parser stops at
// the first flag it does not know, so it may not have seen them.
func formatValues(args []string) []string {
	var values []string

	for i := 0; i < len(args) && args[i] != "--"; i++ {
		name, value, inline := strings.Cut(args[i], "=")

		switch {
		case name == "--format" || name == "-f":
			if !inline && i+1 < len(args) {
				i++
				value = args[i]
			}

			values = append(values, value)
		case strings.HasPrefix(args[i], "-f"):
			values = append(values, strings.TrimPrefix(args[i], "-f"))
		}
	}

	return values
}
