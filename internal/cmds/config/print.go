package config

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// Print writes a table with each key, where its value comes from, and the value.
func (a *answer) Print(s render.Screen) {
	about, skipped := "• "+cmp.Or(relative(a.path), "no config file"), "Nothing is checked:"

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
		for _, key := range []string{
			"linter.preset", "files.exclude", "files.maxSize", "files.generated", "issues.max", "issues.failOn",
			"git.base", "cache",
		} {
			rows = append(rows, a.setting(s, key))
		}

		rows = append(rows, nil)
	}

	for _, name := range slices.Sorted(maps.Keys(a.Linter.Rules)) {
		rows = append(rows, rule(s, name, a.whereRule(name), a.Linter.Rules[name]))
	}

	for i, over := range a.Linter.Overrides {
		if over.Off {
			continue
		}

		rows = append(rows, nil, []render.Cell{{Text: strings.Join(over.Files, ", "), Style: s.Style(render.Bold)}})
		merged := a.Linter.Rules.With(over.Rules)

		for _, name := range slices.Sorted(maps.Keys(over.Rules)) {
			where := a.at(fmt.Sprintf("linter.overrides[%d].rules.%s", i, name))
			rows = append(rows, rule(s, name, where, merged[name]))
		}
	}

	s.Table(rows)
}

// rule returns the row of a rule.
func rule(s render.Screen, name, where string, set rules.RuleConfig) []render.Cell {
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
	block, _, _ := strings.Cut(key, ".")
	where := cmp.Or(a.at(key), "default")

	if a.lines[block+".use"] > 0 && (block == "files" || block == "issues" || block == "git") {
		where = "default" // what a block that is off has does not count
	}

	return []render.Cell{{Text: key}, {Text: where, Style: s.Style(render.Gray)}, {Text: a.value(key)}}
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
		return cmp.Or(strings.Join(a.Files.Exclude, ", "), "nothing")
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

	var i int
	_, _ = fmt.Sscanf(key, "files.exclude[%d]", &i)

	return a.Files.Exclude[i]
}

// whereRule returns where the config last changes a rule, or its preset.
func (a *answer) whereRule(name string) string {
	where := cmp.Or(a.at("linter.rules."+name), a.Linter.Preset)

	for _, i := range a.settings.Overrides {
		where = cmp.Or(a.at(fmt.Sprintf("linter.overrides[%d].rules.%s", i, name)), where)
	}

	return where
}

// at returns the line of the config file that has a key, or "".
func (a *answer) at(key string) string {
	if line := a.lines[key]; line > 0 {
		return filepath.Base(a.path) + ":" + strconv.Itoa(line)
	}

	return ""
}
