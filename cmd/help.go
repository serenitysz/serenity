package cmd

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"strings"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The groups of the commands in the help of serenity.
const (
	codeGroup   = "Check code"
	configGroup = "Set it up"
	ownGroup    = "This Serenity"
)

// pages has where the documentation says more about a command, by its name.
var pages = map[string]string{
	"serenity": "docs/cli", "check": "docs/cli#check-flags", "explain": "docs/cli#explain",
	"suppressions": "docs/suppressions#list", "init": "docs/configuration#create", "config": "docs/configuration#show",
	"migrate": "docs/migrate", "schema": "docs/configuration#schema", "update": "docs/cli#update",
	"cache": "docs/cache", "dir": "docs/cache#location", "info": "docs/cache#size", "clean": "docs/cache#clean",
}

func pageOf(cmd *cobra.Command) string { return cmp.Or(pages[cmd.Name()], "docs/cli#commands") }

func init() {
	for _, name := range []string{codeGroup, configGroup, ownGroup} {
		rootCmd.AddGroup(&cobra.Group{ID: name, Title: name})
	}

	rootCmd.SetHelpFunc(printHelp)
	rootCmd.SetHelpCommand(&cobra.Command{
		Use:   "help [command]",
		Short: "Say what a command does",
		RunE: func(cmd *cobra.Command, args []string) error {
			found, rest, _ := cmd.Root().Find(args)
			if len(rest) > 0 && found.HasSubCommands() {
				return unknownCommandError(found, rest[0])
			}

			found.InitDefaultHelpFlag() // as with --help

			return found.Help()
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			found, _, _ := cmd.Root().Find(args)
			return commandNames(found), cobra.ShellCompDirectiveNoFileComp
		},
	})
}

// printHelp writes what a command does and how to use it. A command that only has others does the same.
func printHelp(cmd *cobra.Command, _ []string) {
	noColor, _ := cmd.Flags().GetBool("no-color")
	render.SetNoColor(noColor)

	var b bytes.Buffer

	s := render.ScreenOn(&b, os.Stdout)

	if path := strings.Fields(cmd.CommandPath())[1:]; len(path) > 0 {
		s.Title(strings.Join(path, " "))
	} else {
		s.Title(version.Version)
	}

	for part := range strings.SplitSeq(cmp.Or(cmd.Long, cmd.Short+"."), "\n\n") {
		if !strings.HasPrefix(part, " ") { // or else a list, which has its own lines
			part = "  " + render.Wrap(part, "  ")
		}

		fmt.Fprintf(s, "\n%s\n", part)
	}

	fmt.Fprintln(s)
	s.Command("usage", cmd.UseLine())
	s.Detail("docs", pageOf(cmd), version.DocsURL+pageOf(cmd), "")

	for _, rows := range [][][]render.Cell{commandRows(s, cmd), exampleRows(s, cmd), flagRows(s, cmd)} {
		if len(rows) > 0 {
			fmt.Fprintln(s)
			s.Table(rows)
		}
	}

	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(s, "\nRun %s to read about one of them.\n", s.Paint(cmd.CommandPath()+" <command> --help", render.Bold))
	}

	_, _ = cmd.OutOrStdout().Write(b.Bytes())
}

func heading(s render.Screen, text string) []render.Cell {
	return []render.Cell{{Text: text, Style: s.Style(render.Bold)}}
}

// commandRows returns the commands that cmd has, in their groups.
func commandRows(s render.Screen, cmd *cobra.Command) (rows [][]render.Cell) {
	groups := cmd.Groups()
	if len(groups) == 0 && cmd.HasAvailableSubCommands() {
		groups = []*cobra.Group{{Title: "Commands"}}
	}

	for i, group := range groups {
		if i > 0 {
			rows = append(rows, nil)
		}

		rows = append(rows, heading(s, group.Title))

		for _, sub := range cmd.Commands() {
			if !sub.IsAvailableCommand() || sub.GroupID != group.ID {
				continue
			}

			link := func(name string) string { return s.Paint(s.Link(name, version.DocsURL+pageOf(sub)), render.Blue) }
			rows = append(rows, []render.Cell{{Text: sub.Name(), Style: link}, {Text: sub.Short}})
		}
	}

	return rows
}

// exampleRows returns the examples of cmd: a command to run in each line, which can have a comment.
func exampleRows(s render.Screen, cmd *cobra.Command) (rows [][]render.Cell) {
	if cmd.Example == "" {
		return nil
	}

	rows = append(rows, heading(s, "Examples"))

	for line := range strings.Lines(cmd.Example) {
		command, comment := strings.TrimSpace(line), ""
		if i := strings.LastIndex(command, " # "); i > 0 {
			command, comment = strings.TrimSpace(command[:i]), command[i+1:]
		}

		rows = append(rows, []render.Cell{
			{Text: command, Style: s.Style(render.Bold)}, {Text: comment, Style: s.Style(render.Gray)},
		})
	}

	return rows
}

// flagRows returns the flags of cmd and those of every command.
func flagRows(s render.Screen, cmd *cobra.Command) (rows [][]render.Cell) {
	add := func(title string, flags *pflag.FlagSet) {
		from := len(rows)

		flags.VisitAll(func(flag *pflag.Flag) {
			if flag.Hidden || flag.Name == "help" {
				return
			}

			value, usage := pflag.UnquoteUsage(flag)
			name := "--" + flag.Name

			if flag.Shorthand != "" {
				name += ", -" + flag.Shorthand
			}

			if value != "" {
				name += " <" + value + ">"
			}

			if len(rows) == from {
				if from > 0 {
					rows = append(rows, nil)
				}

				rows = append(rows, heading(s, title))
			}

			rows = append(rows, []render.Cell{{Text: name, Style: s.Style(render.Blue)}, {Text: usage}})
		})
	}

	add("Flags", cmd.LocalFlags())
	add("Global flags", cmd.InheritedFlags())

	return rows
}
