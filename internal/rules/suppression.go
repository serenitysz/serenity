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

func newSuppression(ruleName, reason string, line int, fileWide, misplaced bool) *Suppression {
	id, known := ruleIDsByName[ruleName]

	return &Suppression{
		RuleName:    ruleName,
		Reason:      reason,
		Line:        line,
		IsFileWide:  fileWide,
		IsMisplaced: misplaced,
		ruleID:      id,
		known:       known,
	}
}

var (
	inlineRegex   = regexp.MustCompile(`@serenity-ignore\s+([\w-]+)(?::\s*(.+))?`)
	fileWideRegex = regexp.MustCompile(`@serenity-ignore-all\s+([\w-]+)(?::\s*(.+))?`)
)

func ProcessSuppressions(comments []*ast.CommentGroup, fset *token.FileSet, decls []ast.Decl, pkgPos token.Pos) []Suppression {
	var suppressions []Suppression

	pkgLine := fset.Position(pkgPos).Line

	for _, cg := range comments {
		if cg == nil {
			continue
		}

		for _, comment := range cg.List {
			if comment == nil || !strings.Contains(comment.Text, SuppressionMarker) {
				continue
			}

			line := fset.Position(comment.Pos()).Line

			sup := parseSuppression(comment.Text, line, pkgLine)
			if sup != nil {
				suppressions = append(suppressions, *sup)
			}
		}
	}

	return suppressions
}

func parseSuppression(text string, line int, pkgLine int) *Suppression {
	text = strings.TrimSpace(text)

	if match := fileWideRegex.FindStringSubmatch(text); match != nil {
		misplaced := line >= pkgLine

		ruleName := match[1]
		reason := ""
		if len(match) > 2 {
			reason = match[2]
		}

		return newSuppression(ruleName, reason, line, true, misplaced)
	}

	if match := inlineRegex.FindStringSubmatch(text); match != nil {
		ruleName := match[1]
		reason := ""
		if len(match) > 2 {
			reason = match[2]
		}

		return newSuppression(ruleName, reason, line, false, false)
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
