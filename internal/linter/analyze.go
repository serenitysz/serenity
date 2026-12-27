package linter

import (
	"go/ast"
	"slices"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
)

// Analyze runs the rules on the files of one package, without fixes, and returns their issues
// in file order, in the memory of dst when they fit. It counts them in params.first and skips
// the files that one excludes.
func (l *Linter) Analyze(params AnalysisParams, dst []rules.Issue) []rules.Issue {
	n := len(params.pkgFiles)
	size := func(i int) int { return len(params.pkgSrcs[i]) }

	if !l.splits(n, size) {
		for i, path := range params.pkgPaths {
			if params.first.excludes(path) {
				continue
			}

			start := len(dst)
			dst = l.analyzeFile(params, i, dst)
			params.first.add(path, len(dst)-start)
		}

		return dst
	}

	results := make([][]rules.Issue, n)
	buffers := make([]*[]rules.Issue, n)

	l.forEachLargestFirst(n, size, func(i int) {
		if !params.first.excludes(params.pkgPaths[i]) {
			buffers[i] = issueBuffers.Get().(*[]rules.Issue)
			results[i] = l.analyzeFile(params, i, (*buffers[i])[:0])
		}

		// Added file by file, not at the end: each one can already exclude the files after it.
		params.first.add(params.pkgPaths[i], len(results[i]))
	})

	total := 0
	for _, issues := range results {
		total += len(issues)
	}

	dst = slices.Grow(dst, total)

	for i, issues := range results {
		dst = append(dst, issues...)

		if buffers[i] != nil {
			*buffers[i] = issues
			issueBuffers.Put(buffers[i])
		}
	}

	return dst
}

// issueBuffers holds the lists that the files of a large package collect their issues in.
var issueBuffers = sync.Pool{New: func() any { return new([]rules.Issue) }}

// analyzeFile runs the rules on one file, applies its suppressions and appends its issues,
// sorted by position, to issues.
func (l *Linter) analyzeFile(params AnalysisParams, i int, issues []rules.Issue) []rules.Issue {
	file := params.pkgFiles[i]
	filePath := params.pkgPaths[i]
	suppressions := params.pkgSups[i]
	before := len(issues)

	runner := rules.Runner{
		File:            file,
		Src:             params.pkgSrcs[i],
		Package:         params.pkgFiles,
		Fset:            params.fset,
		Cfg:             l.Config,
		Unsafe:          l.Unsafe,
		Issues:          &issues,
		ConstCandidates: params.candidates,
		Suppressions:    suppressions,
	}

	l.runFile(&runner, file, params.rules.ForFile(filePath))

	if suppressions != nil {
		rules.SortByPosition(issues[before:])
		issues = append(issues[:before], suppressions.Apply(filePath, issues[before:])...)
	}

	if l.lintGenerated && ast.IsGenerated(file) {
		withholdFixes(issues[before:])
	}

	rules.SortByPosition(issues[before:])

	return issues
}

// withholdFixes marks the issues of a generated file as not fixable: whatever generates the
// file would overwrite a fix, so fixes are not applied to it and must not be offered.
func withholdFixes(issues []rules.Issue) {
	for i := range issues {
		issues[i].Flags &^= rules.IssueFixableFlag | rules.IssueUnsafeFixableFlag
	}
}

func functionContextForDecl(fn *ast.FuncDecl) *rules.FunctionContext {
	name := "anonymous"

	if fn.Name != nil && fn.Name.Name != "" {
		name = fn.Name.Name
	}

	return &rules.FunctionContext{
		Name:             name,
		HasNamedResults:  hasNamedResults(fn.Type),
		ReturnsOnlyError: returnsOnlyError(fn.Type),
	}
}

func functionContextForLit(fn *ast.FuncLit) *rules.FunctionContext {
	return &rules.FunctionContext{
		Name:             "anonymous",
		HasNamedResults:  hasNamedResults(fn.Type),
		ReturnsOnlyError: returnsOnlyError(fn.Type),
	}
}

// returnsOnlyError reports whether a function has exactly one result whose type is the
// predeclared error, as in func() error or func() (err error).
func returnsOnlyError(fnType *ast.FuncType) bool {
	if fnType == nil || fnType.Results == nil || len(fnType.Results.List) != 1 {
		return false
	}

	field := fnType.Results.List[0]
	if len(field.Names) > 1 {
		return false
	}

	ident, ok := field.Type.(*ast.Ident)

	return ok && ident.Name == "error"
}

func hasNamedResults(fnType *ast.FuncType) bool {
	if fnType == nil || fnType.Results == nil {
		return false
	}

	for _, field := range fnType.Results.List {
		if len(field.Names) > 0 {
			return true
		}
	}

	return false
}
