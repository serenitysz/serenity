package linter

import (
	"bytes"
	"slices"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// spot tells an issue from the others by what stays the same when the code around it moves.
type spot struct {
	path string
	rule uint16
	// line is the text of its line, without the indentation, and above and below are those around it.
	line, above, below string
	// about is what the issue names, such as the function, or "" when it is only about the line.
	about string
}

// alike are the ways to find an issue again: in the same place, on the same line of its file, on the
// same line of another file of the package and, when the line is another one, about the same thing.
var alike = [...]func(spot) spot{
	func(s spot) spot { return s },
	func(s spot) spot { return spot{path: s.path, rule: s.rule, line: s.line} },
	func(s spot) spot { return spot{rule: s.rule, line: s.line} },
	func(s spot) spot {
		if s.about == "" {
			return s
		}

		return spot{path: s.path, rule: s.rule, about: s.about}
	},
}

// markOld marks the issues of p that it had before the changes that the run is about, which it leaves
// out. It can run again after files changed.
func (l *Linter) markOld(p *pkg) {
	if l.changes == nil {
		return
	}

	issues, now := l.perhapsNew(p)
	for _, f := range p.files {
		for i := range f.issues {
			f.issues[i].Flags |= rules.IssueOldFlag
		}
	}

	if len(issues) == 0 {
		return
	}

	if p.before == nil {
		for set := l.changes; set != nil; set = set.Merged {
			p.before = append(p.before, l.spotsBefore(p, set, issues))
		}
	}

	old := make([]bool, len(now))
	for _, before := range p.before {
		findAgain(before, now, old)
	}

	for i, issue := range issues {
		if !old[i] {
			issue.Flags &^= rules.IssueOldFlag
		}
	}
}

// findAgain sets old for the spots of now that are those of before, each of which counts once.
func findAgain(before, now []spot, old []bool) {
	found, again := make([]bool, len(before)), make([]bool, len(now))

	for _, key := range alike {
		left := map[spot][]int{}

		for i, s := range before {
			if !found[i] {
				left[key(s)] = append(left[key(s)], i)
			}
		}

		for i, s := range now {
			if same := left[key(s)]; !again[i] && len(same) > 0 {
				old[i], again[i], found[same[0]], left[key(s)] = true, true, true, same[1:]
			}
		}
	}
}

// perhapsNew returns the issues of p that the changes can have brought, and where they are. In a file
// that did not change, that takes a rule that looks at the rest of the package.
func (l *Linter) perhapsNew(p *pkg) ([]*rules.Issue, []spot) {
	var issues []*rules.Issue

	spots := []spot{}

	for i, f := range p.files {
		if len(f.issues) == 0 || !f.depends && !l.changes.Has(f.path) {
			continue
		}

		l.read(p, i)

		lines := bytes.Split(f.src, lineBreak)
		text := func(n int) string {
			if n < 1 || n > len(lines) {
				return ""
			}

			return string(bytes.TrimSpace(lines[n-1]))
		}

		for i := range f.issues {
			issue, n := &f.issues[i], int(f.issues[i].Line)
			issues = append(issues, issue)
			spots = append(spots, spot{f.path, issue.ID, text(n), text(n - 1), text(n + 1), issue.ArgStr1})
		}
	}

	return issues, spots
}

// spotsBefore returns where p had issues before the changes of set. It lints what can have had others:
// the old texts, those of the files that are gone included, and the files of issues.
func (l *Linter) spotsBefore(p *pkg, set *changes.Set, issues []*rules.Issue) []spot {
	texts, err := set.Before(p.job.path)
	if err != nil {
		render.Warnf("%s  all of its issues are here, old ones too: %s", p.job.path, exception.Message(err))
		return []spot{}
	}

	var paths, added []string

	same := map[string][]byte{} // the texts, already read, of files that did not change

	for path, text := range texts {
		if text == nil {
			added = append(added, path)
		} else if !l.skipsFile(path) {
			paths = append(paths, path)
		}
	}

	for _, f := range p.files {
		if _, changed := texts[f.path]; !changed {
			paths, same[f.path] = append(paths, f.path), f.src
		}
	}

	slices.Sort(paths)

	old := newPackage(newPackageJob(p.job.path, paths), paths)
	old.added = added

	var lint []int

	for i, f := range old.files {
		text, changed := texts[f.path]
		if !changed {
			text = same[f.path]
		}

		f.src = text

		if changed || slices.ContainsFunc(issues, func(issue *rules.Issue) bool { return issue.Path == f.path }) {
			lint = append(lint, i)
		}
	}

	parallel.For(l.Workers, len(lint), func(k int) { l.lintFile(old, lint[k]) })
	l.settle(old)

	_, spots := l.perhapsNew(old)

	return spots
}
