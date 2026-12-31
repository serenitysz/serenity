package linter

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/typetest"
)

// fixPass is one pass of a run that fixes a package.
type fixPass struct {
	before, after map[string]string
	fixed         []rules.Issue
}

// fixInMemory fixes a package that is not on the disk. It returns what each pass did, and what is left at the end.
func fixInMemory(l *Linter, src map[string]string) (passes []fixPass, p *pkg, err error) {
	p = inMemory(l, src)

	for i := range p.files {
		l.lintFile(p, i)
	}

	l.settle(p)

	for {
		pass := fixPass{before: p.sources()}

		changed := l.toFix(p)
		if len(changed) == 0 {
			return passes, p, nil
		}

		if len(passes) == maxFixPasses {
			return passes, p, fmt.Errorf("the fixes do not settle in %d passes", maxFixPasses)
		}

		done := map[int]int{}
		for _, i := range changed {
			if fix := p.files[i].fix; fix != nil {
				done[i] = len(fix.issues)
			}
		}

		if err := l.fixPass(p, changed); err != nil {
			return passes, p, err
		}

		for _, i := range changed {
			pass.fixed = append(pass.fixed, p.files[i].fix.issues[done[i]:]...)
		}

		pass.after = p.sources()
		passes = append(passes, pass)
	}
}

// wrongForm matches the start of a suppression, which a fix writes in the right form.
var wrongForm = regexp.MustCompile(`(//+|/\*)?@?serenity[:-]ignore`)

// commentsOf returns the comments of a file without what fixes and gofmt can change: their blanks, and the form of
// a suppression.
func commentsOf(tb testing.TB, src string) []string {
	tb.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}

	var all []string

	for _, group := range file.Comments {
		for _, comment := range group.List {
			text := strings.Join(strings.Fields(comment.Text), "")
			if right := wrongForm.ReplaceAllLiteralString(text, rules.IgnoreDirective); right != text {
				text = strings.TrimSuffix(right, "*/")
			}

			if text != "//" {
				all = append(all, text)
			}
		}
	}

	slices.Sort(all)

	return all
}

// missing returns what a sorted list has and another one does not, as often as it does.
func missing(from, in []string) (all []string) {
	for _, item := range in {
		for len(from) > 0 && from[0] < item {
			from = from[1:]
		}

		if len(from) > 0 && from[0] == item {
			from = from[1:]
		} else {
			all = append(all, item)
		}
	}

	return all
}

// declaration is one of a file but its imports, with the lines that it takes.
type declaration struct {
	text        string // with a space for all blanks
	first, last int
}

func declarationsOf(tb testing.TB, src string) (all []declaration) {
	tb.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		tb.Fatalf("%v\n%s", err, src)
	}

	for _, decl := range file.Decls {
		start := decl.Pos()

		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}

			if d.Doc != nil {
				start = d.Doc.Pos()
			}
		}

		line := func(pos token.Pos) int { return fset.PositionFor(pos, false).Line }
		text := src[start-file.FileStart : decl.End()-file.FileStart]
		all = append(all, declaration{strings.Join(strings.Fields(text), " "), line(start), line(decl.End())})
	}

	return all
}

// needHands has the mistakes in the types that the unsafe fixes of a rule can leave, for the user to correct.
var needHands = map[string]*regexp.Regexp{
	// The compared value can have a type of its own, which bool does not take the place of.
	"no-bool-literal-compare": regexp.MustCompile(`^cannot use .* as bool value`),
	// The package can have another name than its path says.
	"no-redundant-import-alias": regexp.MustCompile(`^undefined: | imported as .* and not used$`),
	// The calls keep the order of the arguments.
	"use-context-first": regexp.MustCompile(`^cannot use .* in argument to `),
	// println(f()) takes all the results of f, and with an argument before them, fmt.Fprintln does not.
	"use-fmt-print": regexp.MustCompile(`^multiple-value `),
}

// aboutTheComments are the rules with a fix that takes comments away, with the reason.
var aboutTheComments = map[string]string{
	"no-redundant-build-tags": "for the parser, a line with build tags is a comment",
}

// leavesMore are the rules with a fix that brings another issue, with the reason.
var leavesMore = map[string]string{
	"no-redundant-build-tags": "the file name says what the last line does, which it could not when there were two",
}

// What fixes leave of the golden code.
func TestFixes(t *testing.T) {
	t.Parallel()

	all := fixtures(t)
	library := goldenLibrary(t)

	for _, f := range sampled(all) {
		for _, opts := range []Options{{Write: true}, {Write: true, Unsafe: true}} {
			for i, cfg := range []*rules.Config{f.cfg, everyRule(t)} {
				name := f.name + "/safe"
				if opts.Unsafe {
					name = f.name + "/unsafe"
				}

				if i == 1 {
					name += "/all"
				}

				t.Run(name, func(t *testing.T) {
					checkFixesOf(t, New(cfg, opts), f.src, library)
				})
			}
		}
	}
}

func hasFixes(t *testing.T, f fixture) bool {
	t.Helper()

	return slices.ContainsFunc(lint(t, New(f.cfg, Options{}), f.src), func(i rules.Issue) bool { return i.IsFixable() })
}

// The same for the golden code written in other ways.
func TestFixesOfChangedCode(t *testing.T) {
	t.Parallel()

	all := fixtures(t)
	library := goldenLibrary(t)

	for _, f := range sampled(all) {
		if !hasFixes(t, f) {
			continue
		}

		for _, c := range append(harmlessChanges, randomLayout(1), randomLayout(2), randomLayout(3), moreParentheses) {
			for _, opts := range []Options{{Write: true}, {Write: true, Unsafe: true}} {
				name := f.name + "/" + c.name
				if opts.Unsafe {
					name += "/unsafe"
				}

				t.Run(name, func(t *testing.T) {
					checkFixesOf(t, New(f.cfg, opts), c.apply(f.src), library)
				})
			}
		}
	}
}

// The same for real code, with all the rules on.
func TestFixesOfTheStandardLibrary(t *testing.T) {
	t.Parallel()

	library, linted, fixed := goldenLibrary(t), 0, 0

	for _, path := range sampled(packagesOfRealCode(library)) {
		t.Run(path, func(t *testing.T) {
			linted++

			for _, pass := range checkFixesOf(t, New(everyRule(t), Options{Write: true, Unsafe: true}), library.Sources(t, path), library) {
				fixed += len(pass.fixed)
			}
		})
	}

	if fixed < linted {
		t.Errorf("only %d fixes in %d packages, which say little of them", fixed, linted)
	}
}

// Each fix is right without the others.
func TestEachFixAlone(t *testing.T) {
	t.Parallel()

	all := fixtures(t)
	library := goldenLibrary(t)

	for _, f := range sampled(all) {
		t.Run(f.name, func(t *testing.T) {
			l := New(f.cfg, Options{Unsafe: true})
			before := lint(t, l, f.src)

			for _, issue := range before {
				if issue.Fix == nil {
					continue
				}

				// Issues can share a fix, as when all of them together make an import useless.
				same := slices.DeleteFunc(slices.Clone(before), func(other rules.Issue) bool { return other.Fix != issue.Fix })

				p := inMemory(l, f.src)
				i := slices.IndexFunc(p.files, func(file *file) bool { return file.path == issue.Path })
				p.files[i].issues = same

				if err := l.fixPass(p, []int{i}); err != nil {
					t.Fatal(err)
				}

				checkPass(t, fixPass{f.src, p.sources(), same}, library, issue.RequiresUnsafeFix())

				if left := lint(t, l, p.sources()); len(left) != len(before)-len(same) && leavesMore[f.name] == "" {
					t.Errorf("the fix of\n%s\nleaves %d issues of %d:\n%s", describeIssues(same), len(left), len(before), describeIssues(left))
				}
			}
		})
	}
}

// checkFixesOf fixes a package, and checks what each pass did and what is left at the end. Code without a library
// does not have to compile: its types are not checked, and a fix can make it so wrong that the engine leaves it.
func checkFixesOf(t *testing.T, l *Linter, src map[string]string, library *typetest.Library) []fixPass {
	t.Helper()

	passes, p, err := fixInMemory(l, src)
	if err != nil {
		if library != nil {
			t.Error(err)
		}

		return passes
	}

	for _, pass := range passes {
		checkPass(t, pass, library, l.Unsafe)

		for name, src := range pass.after {
			if isFormatted(passes[0].before[name]) && !isFormatted(src) {
				t.Errorf("%s is not as gofmt has it any more", name)
			}
		}
	}

	var left []rules.Issue
	for _, f := range p.files {
		left = append(left, f.issues...)
	}

	compareLines(t, issueLines(left), issueLines(lint(t, New(l.main.config, Options{}), p.sources())))

	return passes
}

func checkPass(t *testing.T, pass fixPass, library *typetest.Library, unsafe bool) {
	t.Helper()

	for name, before := range pass.before {
		after := pass.after[name]

		if lost := missing(commentsOf(t, after), commentsOf(t, before)); len(lost) > 0 && !fixedOne(pass, aboutTheComments) {
			t.Errorf("%s loses comments: %s", name, strings.Join(lost, "\n"))
		}

		was, is := declarationsOf(t, before), declarationsOf(t, after)
		if len(was) != len(is) {
			t.Errorf("%s had %d declarations, and has %d", name, len(was), len(is))
			continue
		}

		for i := range was {
			about := slices.ContainsFunc(pass.fixed, func(issue rules.Issue) bool {
				return baseName(issue.Path) == name && was[i].first <= int(issue.Line) && int(issue.Line) <= was[i].last
			})

			if !about && was[i].text != is[i].text {
				t.Errorf("%s: a fix of something else changes\n%s\nto\n%s", name, was[i].text, is[i].text)
			}
		}
	}

	if library == nil {
		return
	}

	wasWrong, wasExported := library.Describe(pass.before)
	isWrong, isExported := library.Describe(pass.after)

	// The same mistake can be there more often, or with the new code in its message.
	wasWrong, isWrong = slices.Compact(wasWrong), slices.Compact(isWrong)

	added := slices.DeleteFunc(missing(wasWrong, isWrong), func(mistake string) bool {
		return unsafe && slices.ContainsFunc(pass.fixed, func(issue rules.Issue) bool {
			known := needHands[rules.GetRuleName(issue.ID)]
			return known != nil && known.MatchString(mistake)
		})
	})
	if len(added) > len(missing(isWrong, wasWrong)) {
		t.Errorf("the fixes break the types: %s\n%s", strings.Join(added, "\n"), describeIssues(pass.fixed))
	}

	if !unsafe && !slices.Equal(wasExported, isExported) {
		t.Errorf("the fixes change what the package exports:\n%s\nto\n%s", wasExported, isExported)
	}
}

// fixedOne reports whether a pass fixed an issue of one of the rules in a table.
func fixedOne(pass fixPass, table map[string]string) bool {
	return slices.ContainsFunc(pass.fixed, func(issue rules.Issue) bool { return table[rules.GetRuleName(issue.ID)] != "" })
}

func isFormatted(src string) bool {
	text, err := format.Source([]byte(src))
	return err == nil && string(text) == src
}

func describeIssues(issues []rules.Issue) string {
	return strings.Join(issueLines(issues), "\n")
}

// A fix in one file can solve an issue of another one. The second run takes both from the cache.
func TestFixesReachTheOtherFiles(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	dir := writeFiles(t, map[string]string{
		"a.go": "package sample\n",
		"b.go": "// Package sample has a comment.\n\npackage sample\n",
	})

	for _, want := range []int{1, 0} {
		issues, err := New(newConfig(warn("use-package-comments"), true), Options{Write: true}).ProcessPath(dir)
		if err != nil {
			t.Fatal(err)
		}

		if len(issues) != want {
			t.Errorf("%d issues instead of %d:\n%s", len(issues), want, describeIssues(issues))
		}
	}
}
