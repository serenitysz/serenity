package config

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// Print writes a table with each key, where its value comes from, and the value.
func (a *answer) Print(s render.Screen) {
	about, skipped := "• no config file", "Nothing is checked:"

	if a.path != "" {
		wd, _ := os.Getwd()
		about = "• " + config.Relative(wd, a.path)
	}

	if a.file == "" {
		s.Title(about)
	} else {
		s.Title(a.file, s.Paint(about, render.Gray))

		skipped = "This file is not checked:"
	}

	fmt.Fprintln(s)

	if a.Linter.Off {
		fmt.Fprintf(s, "%s\n\n", skipped)
		s.Table([][]render.Cell{a.setting(s, cmp.Or(a.settings.SkippedBy, "linter.use"))})

		return
	}

	var rows [][]render.Cell

	if a.file == "" {
		rows = append([][]render.Cell{a.setting(s, "linter.preset")}, a.excluded(s)...)

		for _, key := range []string{"files.maxSize", "files.generated", "issues.max", "issues.failOn", "git.base", "cache"} {
			rows = append(rows, a.setting(s, key))
		}

		rows = append(rows, nil)
	}

	for _, name := range slices.Sorted(maps.Keys(a.Linter.Rules)) {
		rows = append(rows, rule(s, name, a.whereRule(name), a.Linter.Rules[name]))
	}

	for i := range a.Linter.Overrides {
		rows = append(rows, a.override(s, i)...)
	}

	s.Table(rows)
}

// override returns the rows of an override: its files, as their config has them, and its rules.
func (a *answer) override(s render.Screen, i int) [][]render.Cell {
	over := a.Linter.Overrides[i]
	if over.Off {
		return nil
	}

	files := make([]string, len(over.Files))
	for j := range files {
		files[j] = a.lines[fmt.Sprintf("linter.overrides[%d].files[%d]", i, j)].Glob
	}

	rows := [][]render.Cell{nil, {{Text: strings.Join(files, ", "), Style: s.Style(render.Bold)}}}
	merged := a.Linter.Rules.With(over.Rules)

	for _, name := range slices.Sorted(maps.Keys(over.Rules)) {
		where := a.at(fmt.Sprintf("linter.overrides[%d].rules.%s", i, name))
		rows = append(rows, rule(s, name, where, merged[name]))
	}

	return rows
}

// rule returns the row of a rule.
func rule(s render.Screen, name, where string, set *rules.RuleConfig) []render.Cell {
	severity, settings := set.Severity, set.Settings()
	if set.Off {
		severity, settings = rules.SeverityOff, ""
	}

	colors := map[string]string{"error": render.Red, "warn": render.Yellow, "info": render.Blue, "off": render.Gray}

	return []render.Cell{
		{Text: name}, {Text: where, Style: s.Style(render.Gray)}, {Text: severity, Style: s.Style(colors[severity])},
		{Text: settings},
	}
}

// setting returns the row of a key that is not a rule.
func (a *answer) setting(s render.Screen, key string) []render.Cell {
	where := cmp.Or(a.at(key), "default")

	return []render.Cell{{Text: key}, {Text: where, Style: s.Style(render.Gray)}, {Text: a.value(key)}}
}

// excluded returns the row of files.exclude, which has one more for each other config file with patterns.
func (a *answer) excluded(s render.Screen) (rows [][]render.Cell) {
	const key = "files.exclude"

	var (
		file  string   // the one of the last row
		globs []string // those in it
	)

	for i := range a.Files.Exclude {
		item := fmt.Sprintf(key+"[%d]", i)
		at := a.lines[item]

		if at.File != file {
			file, globs, rows = at.File, nil, append(rows, a.setting(s, item))
			rows[len(rows)-1][0].Text = ""
		}

		last := rows[len(rows)-1]
		globs = append(globs, at.Glob)
		last[len(last)-1].Text = strings.Join(globs, ", ")
	}

	if rows == nil {
		return [][]render.Cell{a.setting(s, key)}
	}

	rows[0][0].Text = key

	return rows
}

func (a *answer) value(key string) string {
	limit := func(n int64) string {
		if n == 0 {
			return "no limit"
		}

		return strconv.FormatInt(n, 10)
	}

	switch key {
	case "linter.use":
		return "false"
	case "linter.preset":
		return a.Linter.Preset
	case "files.exclude":
		return "nothing"
	case "files.maxSize":
		return limit(a.Files.MaxSize)
	case "files.generated":
		return a.Files.Generated
	case "issues.max":
		return limit(int64(a.Issues.Max))
	case "issues.failOn":
		return a.Issues.FailOn
	case "git.base":
		return cmp.Or(a.Git.Base, "the default branch of origin")
	case "cache":
		return map[bool]string{false: "on", true: "off"}[bool(a.Cache.Off)]
	}

	return a.lines[key].Glob
}

// whereRule returns where the config last changes a rule, or its preset.
func (a *answer) whereRule(name string) string {
	where := cmp.Or(a.at("linter.rules."+name), a.Linter.Preset)

	for _, i := range a.settings.Overrides {
		where = cmp.Or(a.at(fmt.Sprintf("linter.overrides[%d].rules.%s", i, name)), where)
	}

	return where
}

// at returns the config file that has a key, and the line there, or "". The file is as the current folder sees it or,
// when that is in the folder of the config, as the config does.
func (a *answer) at(key string) string {
	at := a.lines[key]
	if at.Line == 0 {
		return ""
	}

	folder, around := a.folder()
	if !around {
		folder, _ = os.Getwd()
	}

	return config.Relative(folder, at.File) + ":" + strconv.Itoa(at.Line)
}
