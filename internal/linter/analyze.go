package linter

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/token"
	"os"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

type visitFrame struct {
	prevFunc      *rules.FunctionContext
	prevLoopDepth int
	switchedFunc  bool
	enteredLoop   bool
	enteredConst  bool
}

// Starting capacities: issues a file usually has, and how deep its syntax tree usually nests.
const (
	issuesPerFileHint = 8
	nestingHint       = 64
)

func (l *Linter) Analyze(params AnalysisParams) ([]rules.Issue, error) {
	constCandidates := l.buildConstCandidates(params)
	n := len(params.pkgFiles)

	// A limited run stops after the first issues in file order, so it stays sequential.
	if params.shouldStop != nil {
		allIssues := make([]rules.Issue, 0, n*issuesPerFileHint)

		for i := range n {
			issues, err := l.analyzeFile(params, i, constCandidates, len(allIssues))
			allIssues = append(allIssues, issues...)

			if err != nil {
				return allIssues, err
			}
		}

		return allIssues, nil
	}

	results := make([][]rules.Issue, n)
	errs := make([]error, n)

	l.forEachLargestFirst(n, func(i int) int { return fileSize(params, i) }, func(i int) {
		results[i], errs[i] = l.analyzeFile(params, i, constCandidates, 0)
	})

	total := 0
	for i := range results {
		total += len(results[i])
	}

	allIssues := make([]rules.Issue, 0, total)

	for i := range results {
		allIssues = append(allIssues, results[i]...)

		if errs[i] != nil {
			return allIssues, errs[i]
		}
	}

	return allIssues, nil
}

func fileSize(params AnalysisParams, i int) int {
	if f := params.fset.File(params.pkgFiles[i].Pos()); f != nil {
		return f.Size()
	}

	return 0
}

// analyzeFile runs the rules on one file, applies its suppressions and writes it back when a
// fix changed it. prior is how many issues earlier files of the package reported, for the
// issue limit.
func (l *Linter) analyzeFile(
	params AnalysisParams, i int, constCandidates map[*ast.Ident]struct{}, prior int,
) ([]rules.Issue, error) {
	file := params.pkgFiles[i]
	filePath := params.pkgPaths[i]
	issues := make([]rules.Issue, 0, finalFileIssueCap)
	suppressions := params.suppressions[filePath]

	generated := l.lintGenerated && ast.IsGenerated(file)

	runner := rules.Runner{
		File:            file,
		Fset:            params.fset,
		Cfg:             l.Config,
		Unsafe:          l.Unsafe,
		Issues:          &issues,
		IssuesCount:     new(uint16),
		ConstCandidates: constCandidates,
		Autofix:         params.autofix && !generated,
		Suppressions:    suppressions,
		MaxIssues:       params.maxIssues,
	}

	// Without a limit there is nothing to stop for: a nil ShouldStop keeps a closure call off
	// every node.
	if params.shouldStop != nil {
		runner.ShouldStop = func() bool {
			return params.shouldStop(prior + len(issues))
		}
	}

	l.runFile(&runner, file, params.rules.ForFile(filePath))
	runner.FinishWalk()

	issues = rules.ApplySuppressions(filePath, issues, suppressions)
	if generated {
		withholdFixes(issues)
	}

	if !runner.Modified {
		return issues, nil
	}

	if l.commentsOnDemand {
		// The file may have been parsed without its comments: writing it would delete them.
		return issues, exception.InternalError("a fix changed %q in a run that cannot write", filePath)
	}

	var buf bytes.Buffer

	if err := format.Node(&buf, params.fset, file); err != nil {
		return issues, exception.InternalError("could not format %q after applying fixes: %w", filePath, err)
	}

	if err := os.WriteFile(filePath, buf.Bytes(), defaultFileMode); err != nil {
		return issues, exception.InternalError("could not write %q after applying fixes: %w", filePath, err)
	}

	return issues, nil
}

// withholdFixes marks the issues of a generated file as not fixable: whatever generates the
// file would overwrite a fix, so fixes are not applied to it and must not be offered.
func withholdFixes(issues []rules.Issue) {
	for i := range issues {
		issues[i].Flags &^= rules.IssueFixableFlag | rules.IssueUnsafeFixableFlag
	}
}

// runFile runs the active rules on every node of file, keeping runner's view of the
// ancestors and of the enclosing function in step with the walk.
//
// It stays one closure: ast.Inspect calls it for every node, and moving its paths into
// helpers (a method value, or calls on leaving a node) made BenchmarkAnalyzeMatrix 2 to 10%
// slower.
// @serenity-ignore max-func-lines: the per-node walk, kept whole for speed (see above)
func (l *Linter) runFile(runner *rules.Runner, file *ast.File, active *ActiveRules) {
	if active == nil {
		return
	}

	stack := make([]visitFrame, 0, nestingHint)
	nodeStack := make([]ast.Node, 0, nestingHint)

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			if len(stack) == 0 {
				runner.Parent = nil
				return true
			}

			frame := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			if len(nodeStack) > 0 {
				nodeStack = nodeStack[:len(nodeStack)-1]
			}
			runner.Stack = nodeStack
			runner.Parent = lastNode(nodeStack)
			restoreTraversalState(runner, frame)

			return true
		}

		// Leaves have no children and change no traversal state. Returning false skips the
		// nil callback ast.Walk makes after a node's children, and with it a frame. They are
		// about half the nodes of a file.
		switch n.(type) {
		case *ast.Ident:
			// No rule looks at identifiers alone.
			return false
		case *ast.BasicLit:
			parent := lastNode(nodeStack)
			runner.Parent = parent
			nodeStack = append(nodeStack, n)
			runner.Stack = nodeStack

			active.Run(runner, n)

			nodeStack = nodeStack[:len(nodeStack)-1]
			runner.Stack = nodeStack
			runner.Parent = parent

			return false
		}

		runner.Parent = lastNode(nodeStack)

		frame := applyTraversalState(runner, n)
		stack = append(stack, frame)
		nodeStack = append(nodeStack, n)
		runner.Stack = nodeStack

		active.Run(runner, n)

		if runner.ReachedMax() || (runner.ShouldStop != nil && runner.ShouldStop()) {
			stack = stack[:len(stack)-1]
			nodeStack = nodeStack[:len(nodeStack)-1]
			runner.Stack = nodeStack
			runner.Parent = lastNode(nodeStack)
			restoreTraversalState(runner, frame)

			return false
		}

		return true
	})
}

func lastNode(stack []ast.Node) ast.Node {
	if len(stack) == 0 {
		return nil
	}

	return stack[len(stack)-1]
}

func applyTraversalState(runner *rules.Runner, node ast.Node) visitFrame {
	frame := visitFrame{}

	switch n := node.(type) {
	case *ast.FuncDecl:
		frame.prevFunc = runner.CurrentFunc
		frame.prevLoopDepth = runner.LoopDepth
		frame.switchedFunc = true
		runner.CurrentFunc = functionContextForDecl(n)
		runner.LoopDepth = 0
	case *ast.FuncLit:
		frame.prevFunc = runner.CurrentFunc
		frame.prevLoopDepth = runner.LoopDepth
		frame.switchedFunc = true
		runner.CurrentFunc = functionContextForLit(n)
		runner.LoopDepth = 0
	case *ast.ForStmt, *ast.RangeStmt:
		frame.enteredLoop = true
		runner.LoopDepth++
	case *ast.GenDecl:
		if n.Tok == token.CONST {
			frame.enteredConst = true
			runner.ConstDepth++
		}
	}

	return frame
}

func restoreTraversalState(runner *rules.Runner, frame visitFrame) {
	if frame.enteredLoop {
		runner.LoopDepth--
	}

	if frame.enteredConst {
		runner.ConstDepth--
	}

	if frame.switchedFunc {
		runner.CurrentFunc = frame.prevFunc
		runner.LoopDepth = frame.prevLoopDepth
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
