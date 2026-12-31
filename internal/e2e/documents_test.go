package e2e

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// checkDocument is what serenity check -f json promises. A field that is not here fails the test.
type checkDocument struct {
	Version     int
	Serenity    string
	Diagnostics []diagnostic
	Summary     *struct {
		Total, Errors, Warnings, Infos int
		Fixable, UnsafeFixable, Fixed  int
		FixPasses, Suppressed          int
		FailOn                         string
		Failed, LimitReached           bool
		Changes                        *struct {
			Since, Commit string
			Staged        bool
			Files         *int
		}
	}
	Error *struct {
		Kind, Message, Hint string
		Problems            []struct {
			Path, Key, Message, Suggestion string
			Line, Column                   int
		}
	}
}

type editPosition struct{ Line, Column, Offset int }

type diagnostic struct {
	Rule, Severity, Path, Message, Fix, Docs string
	ID, Line, Column, EndColumn              int
	Source                                   *string
	Edits                                    []struct {
		Start, End editPosition
		Text       string
	}
}

// sarifDocument has the parts of a SARIF log that code scanning reads.
type sarifDocument struct {
	Version string
	Runs    []struct {
		ColumnKind string
		Tool       struct {
			Driver struct {
				Name, Version string
				Rules         []struct{ ID, HelpURI string }
			}
		}
		Results []struct {
			RuleID    string
			RuleIndex int
			Level     string
			Message   struct{ Text string }
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct{ URI, URIBaseID string }
					Region           struct{ StartLine, StartColumn, EndColumn int }
				}
			}
		}
		Invocations []struct{ ExecutionSuccessful bool }
	}
}

var (
	crash = regexp.MustCompile(`(?m)^(panic|fatal error): |^goroutine \d+ \[`)
	// styles are the colors and the links of Serenity, and control is what else a terminal would obey.
	styles  = regexp.MustCompile("\x1b\\[[0-9;]*m|\x1b]8;;[^\x1b]*\x1b\\\\")
	control = regexp.MustCompile(`[^\P{Cc}\n\t]|[\x{202a}-\x{202e}\x{2066}-\x{2069}]`)
)

// audit checks what holds for every run, whatever it prints: it does not crash, a text ends with a line
// break or with a question and has no control characters, and a document of a check is one that a program can
// rely on.
func (s *script) audit(args []string, code int, stdout, stderr string) {
	s.Helper()

	for _, text := range []string{stdout, stderr} {
		if crash.MatchString(text) {
			s.fail("it crashed:\n%s", text)
		}

		if text != "" && !strings.HasSuffix(text, "\n") && !strings.HasSuffix(text, "\n> ") {
			s.fail("no line break at the end of %q", text)
		}

		if s.terminal != "" {
			text = strings.ReplaceAll(text, "\r\n", "\n") // as it goes to the next line
		}

		if !strings.HasPrefix(text, "{") && control.MatchString(styles.ReplaceAllString(text, "")) {
			s.fail("a control character in %q", text)
		}
	}

	switch {
	case len(args) == 0 || args[0] != "check":
	case strings.HasPrefix(stdout, `{"version":`):
		s.auditJSON(args, code, stdout)
	case strings.HasPrefix(stdout, `{"$schema":"https://json.schemastore.org/sarif`):
		s.auditSARIF(stdout)
	}
}

func (s *script) auditJSON(args []string, code int, text string) checkDocument {
	s.Helper()

	var doc checkDocument

	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	s.try(decoder.Decode(&doc))

	sum := doc.Summary
	if decoder.More() || doc.Version != 1 || doc.Serenity != thisVersion || doc.Error == nil && sum == nil {
		s.fail("not one document of version 1, with a summary or an error: %s", text)
	}

	if doc.Error != nil {
		kind := map[int]string{2: "usage or config", 3: "internal"}[code]
		if doc.Error.Message == "" || !strings.Contains(kind, doc.Error.Kind) || (doc.Diagnostics == nil) != (sum == nil) {
			s.fail("exit code %d with the error %+v", code, doc.Error)
		}

		// Only what is wrong with a folder below leaves the rest of the run as it is.
		if sum != nil && len(doc.Error.Problems) == 0 {
			s.fail("a summary with the error %+v", doc.Error)
		}
	}

	if sum == nil {
		return doc
	}

	severities, fixes, last := map[string]int{}, map[string]int{}, diagnostic{}

	for _, d := range doc.Diagnostics {
		severities[d.Severity]++
		fixes[d.Fix]++

		if (len(d.Edits) > 0) != (d.Fix == "safe" || d.Fix == "unsafe") {
			s.fail("unexpected edits for fix %q: %+v", d.Fix, d)
		}

		if cmp.Or(cmp.Compare(last.Path, d.Path), cmp.Compare(last.Line, d.Line), cmp.Compare(last.Column, d.Column)) > 0 {
			s.fail("%+v comes after %+v", d, last)
		}

		if last = d; d.Fix != "fixed" && !slices.Contains(args, "--staged") {
			s.auditPlace(d)
		}
	}

	total := len(doc.Diagnostics)
	want := []int{total, severities["error"], severities["warn"], severities["info"], fixes["safe"], fixes["unsafe"], fixes["fixed"]}
	got := []int{sum.Total, sum.Errors, sum.Warnings, sum.Infos, sum.Fixable, sum.UnsafeFixable, sum.Fixed}

	if !slices.Equal(got, want) || sum.Errors+sum.Warnings+sum.Infos != total || sum.Failed != (code != 0) {
		s.fail("exit code %d, and the diagnostics add up to %v: %+v", code, want, sum)
	}

	return doc
}

// auditPlace checks that a diagnostic points to a place in the file, whose line is its source.
func (s *script) auditPlace(d diagnostic) {
	s.Helper()

	data, err := os.ReadFile(s.path(d.Path))
	if err != nil {
		return // it says so
	}

	text := string(data)
	end := 0
	for _, e := range d.Edits {
		if e.Start.Offset < end || e.Start.Offset > e.End.Offset || e.End.Offset > len(text) {
			s.fail("edits out of order or out of bounds: %+v", d)
		}
		for _, pos := range []editPosition{e.Start, e.End} {
			before := text[:pos.Offset]
			if pos.Line != 1+strings.Count(before, "\n") || pos.Column != pos.Offset-strings.LastIndexByte(before, '\n') {
				s.fail("edit position does not match its offset: %+v", d)
			}
		}
		end = e.End.Offset
	}

	line := ""
	if lines := strings.Split(text, "\n"); d.Line <= len(lines) {
		line = strings.TrimSuffix(lines[d.Line-1], "\r")
	}

	inside := d.Line >= 1 && d.Column >= 1 && d.Column <= len(line)+1 && (d.EndColumn == 0 || d.EndColumn > d.Column)

	switch source := strings.ToValidUTF8(line, "\ufffd"); {
	case !inside, d.Source != nil && *d.Source != source, d.Source == nil && len(line) > 0 && len(line) <= 1024:
		s.fail("%+v is not in line %q", d, line)
	}
}

func (s *script) auditSARIF(text string) sarifDocument {
	s.Helper()

	var doc sarifDocument

	s.try(json.Unmarshal([]byte(text), &doc))

	if doc.Version != "2.1.0" || len(doc.Runs) != 1 || len(doc.Runs[0].Invocations) != 1 {
		s.fail("not a SARIF log of one run: %s", text)
	}

	for _, result := range doc.Runs[0].Results {
		if rules := doc.Runs[0].Tool.Driver.Rules; result.RuleIndex >= len(rules) || rules[result.RuleIndex].ID != result.RuleID {
			s.fail("%+v has the index of another rule", result)
		}
	}

	return doc
}

// again runs a check another time, with one thread and with the cache of the first, unless it changes
// files. The number of threads and the cache never change what it says.
func (s *script) again(args []string, code int, stdout, stderr string) {
	s.Helper()

	if len(args) == 0 || args[0] != "check" || slices.ContainsFunc(args, isWrite) || slices.ContainsFunc(s.env, appends) {
		return
	}

	again, out, errs := s.start(s.binary, args, append(slices.Clone(s.env), "GOMAXPROCS=1"))
	if again != code || out != stdout || errs != stderr {
		s.fail("the second run ends with %d, and not with %d:\n%s", again, code, difference(stdout+stderr, out+errs))
	}
}

func isWrite(arg string) bool {
	return arg == "--write" || strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "w")
}

// appends reports whether a variable makes a run add to a file that is there.
func appends(variable string) bool { return strings.HasPrefix(variable, "GITHUB_STEP_SUMMARY=") }

// formats runs a check with every format at once, and compares what the others say with the JSON.
func (s *script) formats(not string, args []string) {
	s.Helper()

	run := append([]string{"check"}, args...)
	for _, format := range []string{"json", "sarif", "concise", "github", "markdown", "pretty"} {
		run = append(run, "-f", format+"="+filepath.Join(s.root, format))
	}

	code, stdout, stderr := s.execute(s.binary, not, run)
	if stdout != "" || stderr != "" {
		s.fail("all goes to files, but this: %s%s", stdout, stderr)
	}

	var concise, github strings.Builder

	issues := s.auditJSON(args, code, s.read(filepath.Join(s.root, "json"))).Diagnostics

	for _, d := range issues {
		mark := map[string]string{"safe": " [fixable]", "unsafe": " [unsafe fix]"}[d.Fix]
		fix := map[string]string{"safe": " (fix with serenity check --write)", "unsafe": " (fix with serenity check --write --unsafe)"}[d.Fix]
		level := map[string]string{"error": "error", "warn": "warning", "info": "notice"}[d.Severity]
		end := ""

		if d.EndColumn > 0 {
			end = fmt.Sprintf(",endColumn=%d", d.EndColumn)
		}

		fmt.Fprintf(&concise, "%s:%d:%d: %s %s: %s%s\n",
			pictures(d.Path), d.Line, d.Column, d.Severity, d.Rule, d.Message, mark)
		fmt.Fprintf(&github, "::%s file=%s,line=%d,col=%d%s,title=serenity%%3A %s::%s%s\n",
			level, property.Replace(d.Path), d.Line, d.Column, end, d.Rule, data.Replace(d.Message), fix)
	}

	for name, want := range map[string]string{"concise": concise.String(), "github": github.String()} {
		if got := s.read(filepath.Join(s.root, name)); strings.ToValidUTF8(got, "\ufffd") != want {
			s.fail("%s and json do not agree:\n%s", name, difference(want, got))
		}
	}

	if rows := strings.Count(s.read(filepath.Join(s.root, "markdown")), "\n| ") - 2; rows != len(issues) && len(issues) > 0 {
		s.fail("markdown has %d rows, and json %d issues", rows, len(issues))
	}

	if hints := strings.Count(s.read(filepath.Join(s.root, "pretty")), "\nHint:\n"); hints != len(issues) {
		s.fail("pretty has %d issues, and json %d", hints, len(issues))
	}

	s.compareSARIF(issues)
}

// pictures returns a text as a terminal gets it.
func pictures(text string) string {
	return control.ReplaceAllStringFunc(strings.ReplaceAll(text, "\n", "␊"), func(c string) string {
		switch {
		case c < " ":
			return string('␀' + rune(c[0]))
		case c == "\x7f":
			return "␡"
		default:
			return "\uFFFD"
		}
	})
}

var (
	data     = strings.NewReplacer("%", "%25", "\n", "%0A", "\r", "%0D")
	property = strings.NewReplacer("%", "%25", "\n", "%0A", "\r", "%0D", ":", "%3A", ",", "%2C")
)

func (s *script) compareSARIF(issues []diagnostic) {
	s.Helper()

	results := s.auditSARIF(s.read(filepath.Join(s.root, "sarif"))).Runs[0].Results
	if len(results) != len(issues) {
		s.fail("sarif has %d results, and json %d issues", len(results), len(issues))
	}

	for i, d := range issues {
		place := results[i].Locations[0].PhysicalLocation
		name, err := url.PathUnescape(strings.TrimPrefix(place.ArtifactLocation.URI, "file://"))
		s.try(err)

		got := fmt.Sprintln(results[i].RuleID, results[i].Level, results[i].Message.Text, path.Base(name),
			place.Region.StartLine, place.Region.StartColumn)
		want := fmt.Sprintln(d.Rule, map[string]string{"error": "error", "warn": "warning", "info": "note"}[d.Severity], d.Message,
			path.Base(d.Path), d.Line, s.utf16Column(d))

		if strings.ToValidUTF8(got, "\ufffd") != want {
			s.fail("sarif and json do not agree: %s%s", got, want)
		}
	}
}

// utf16Column returns the column of a diagnostic in the units of SARIF.
func (s *script) utf16Column(d diagnostic) int {
	data, err := os.ReadFile(s.path(d.Path))
	if err != nil {
		return d.Column
	}

	line := strings.Split(string(data), "\n")[d.Line-1]

	return len(utf16.Encode([]rune(line[:d.Column-1]))) + 1
}
