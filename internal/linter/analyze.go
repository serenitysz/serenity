package linter

import (
	"go/ast"
	"go/token"
	"slices"
	"sync"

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

// Analyze runs the rules on the files of one package, without fixes, and returns their issues
// in file order. It counts them in params.first and skips the files that one excludes.
func (l *Linter) Analyze(params AnalysisParams) []rules.Issue {
	n := len(params.pkgFiles)
	results := make([][]rules.Issue, n)
	buffers := make([]*[]rules.Issue, n)

	l.forEachLargestFirst(n, func(i int) int { return fileSize(params, i) }, func(i int) {
		if !params.first.excludes(params.pkgPaths[i]) {
			buffers[i] = issueBuffers.Get().(*[]rules.Issue)
			results[i] = l.analyzeFile(params, i, (*buffers[i])[:0])
		}

		// Added file by file, not at the end: each one can already exclude the files after it.
		params.first.add(params.pkgPaths[i], len(results[i]))
	})

	all := slices.Concat(results...)

	for i, buffer := range buffers {
		if buffer != nil {
			*buffer = results[i]
			issueBuffers.Put(buffer)
		}
	}

	return all
}

// issueBuffers holds the lists that files collect their issues in, before those of a package
// are joined.
var issueBuffers = sync.Pool{New: func() any {
	buffer := make([]rules.Issue, 0, finalFileIssueCap)
	return &buffer
}}

func fileSize(params AnalysisParams, i int) int {
	if f := params.fset.File(params.pkgFiles[i].Pos()); f != nil {
		return f.Size()
	}

	return 0
}

// analyzeFile runs the rules on one file and applies its suppressions. The issues come sorted
// by position, in the memory of issues, which is empty, when they fit.
func (l *Linter) analyzeFile(params AnalysisParams, i int, issues []rules.Issue) []rules.Issue {
	file := params.pkgFiles[i]
	filePath := params.pkgPaths[i]
	suppressions := params.suppressions[filePath]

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

	issues = rules.ApplySuppressions(filePath, issues, suppressions)
	if l.lintGenerated && ast.IsGenerated(file) {
		withholdFixes(issues)
	}

	rules.SortByPosition(issues)

	return issues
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
