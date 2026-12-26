package rules

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"
)

type Suppression struct {
	RuleName    string
	Reason      string
	Line        int
	IsFileWide  bool // If true, applies to all occurrences in the file
	IsMisplaced bool // If true, file-wide ignore is placed after package declaration

	ruleID uint16 // id of RuleName, valid when known
	known  bool
}

// SuppressionMarker starts every suppression comment; comments without it skip the regexps.
// SuppressionMarker starts every suppression comment.
const SuppressionMarker = "@serenity-ignore"

// Covers reports whether the suppression applies to an issue of rule id on line. An inline
// suppression covers its own line and the next one, so it works at the end of the line or on
// the line above.
func (s *Suppression) Covers(id uint16, line int) bool {
	if !s.known || s.ruleID != id {
		return false
	}

	return s.IsFileWide || line == s.Line || line == s.Line+1
}

var ruleIDsByName = func() map[string]uint16 {
	ids := make(map[string]uint16, len(registry))
	for id, meta := range registry {
		ids[meta.Name] = id
	}

	return ids
}()

// resolved returns s with the rule it names looked up.
func (s Suppression) resolved() *Suppression {
	s.ruleID, s.known = ruleIDsByName[s.RuleName]
	return &s
}

var (
	inlineRegex   = regexp.MustCompile(`@serenity-ignore\s+([\w-]+)(?::\s*(.+))?`)
	fileWideRegex = regexp.MustCompile(`@serenity-ignore-all\s+([\w-]+)(?::\s*(.+))?`)
)

// The capture groups of both regular expressions. An unmatched reason is empty.
const (
	ruleGroup   = 1
	reasonGroup = 2
)

func ProcessSuppressions(
	comments []*ast.CommentGroup, fset *token.FileSet, decls []ast.Decl, pkgPos token.Pos,
) []Suppression {
	var suppressions []Suppression

	pkgLine := fset.PositionFor(pkgPos, false).Line

	for _, cg := range comments {
		if cg == nil {
			continue
		}

		for _, comment := range cg.List {
			if comment == nil || !strings.Contains(comment.Text, SuppressionMarker) {
				continue
			}

			line := fset.PositionFor(comment.Pos(), false).Line

			sup := parseSuppression(comment.Text, line, pkgLine)
			if sup != nil {
				suppressions = append(suppressions, *sup)
			}
		}
	}

	return suppressions
}

// parseSuppression returns the suppression in the text of a comment, or nil. One that starts
// the comment counts even when it names no rule, to warn about it. Later in the text, after
// words or another tool's comment, only the name of a rule tells it from prose about the
// marker, and quotes always mean prose.
func parseSuppression(text string, line int, pkgLine int) *Suppression {
	text = strings.TrimSpace(text)

	before, _, _ := strings.Cut(text, SuppressionMarker)
	before = strings.TrimRight(before, " \t")

	if strings.HasSuffix(before, "`") || strings.HasSuffix(before, `"`) {
		return nil
	}

	sup := matchSuppression(text, line, pkgLine)
	if sup != nil && !sup.known && strings.Trim(before, "/* \t\n") != "" {
		return nil
	}

	return sup
}

func matchSuppression(text string, line int, pkgLine int) *Suppression {
	if match := fileWideRegex.FindStringSubmatch(text); match != nil {
		return Suppression{
			RuleName:    match[ruleGroup],
			Reason:      match[reasonGroup],
			Line:        line,
			IsFileWide:  true,
			IsMisplaced: line >= pkgLine,
		}.resolved()
	}

	if match := inlineRegex.FindStringSubmatch(text); match != nil {
		return Suppression{RuleName: match[ruleGroup], Reason: match[reasonGroup], Line: line}.resolved()
	}

	return nil
}

func GetRuleName(id uint16) string {
	meta, ok := GetMetadata(id)
	if !ok {
		return ""
	}
	return meta.Name
}

// stackSuppressions is how many suppressions a file can have before ApplySuppressions
// allocates its bookkeeping on the heap.
const stackSuppressions = 64

// ApplySuppressions drops the issues a suppression covers and appends a warning for each
// suppression that is misplaced or covers no issue. A suppression counts as used when it
// covers an issue, exactly as when it drops one.
func ApplySuppressions(path string, issues []Issue, suppressions []Suppression) []Issue {
	if len(suppressions) == 0 {
		return issues
	}

	var (
		usedBuf [stackSuppressions]bool
		used    []bool
	)
	if len(suppressions) <= len(usedBuf) {
		used = usedBuf[:len(suppressions)]
	} else {
		used = make([]bool, len(suppressions))
	}

	kept := issues[:0]

	for _, issue := range issues {
		line := issue.LineNumber()
		covered := false

		for j := range suppressions {
			if suppressions[j].Covers(issue.ID, line) {
				used[j] = true
				covered = true
			}
		}

		if !covered {
			kept = append(kept, issue)
		}
	}

	return appendSuppressionWarnings(kept, path, suppressions, used)
}

// appendSuppressionWarnings appends a warning for each suppression that is misplaced, or that
// covered no issue (used[j] is false).
func appendSuppressionWarnings(kept []Issue, path string, suppressions []Suppression, used []bool) []Issue {
	for j := range suppressions {
		sup := &suppressions[j]

		switch {
		case sup.IsMisplaced:
			kept = append(kept, Issue{
				Path:     path,
				ID:       MisplacedFileWideIgnoreID,
				Line:     uint32(sup.Line),
				Severity: SeverityWarn,
				ArgStr1:  sup.RuleName,
			})
		case !used[j]:
			line := sup.Line
			if sup.IsFileWide {
				line = 1
			}

			kept = append(kept, Issue{
				Path:     path,
				ID:       UnusedSuppressionID,
				Line:     uint32(line),
				Severity: SeverityWarn,
				ArgStr1:  sup.RuleName,
			})
		}
	}

	return kept
}
