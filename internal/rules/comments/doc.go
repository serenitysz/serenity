// Package comments has the rules about the comments that say what a package and its names are for.
package comments

import (
	"cmp"
	"go/ast"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// firstLine returns the first line of a comment that says something, or "": not one for a tool, such as
// //go:generate, nor one that only says that the name is deprecated.
func firstLine(doc *ast.CommentGroup) string {
	if doc == nil {
		return ""
	}

	for _, comment := range doc.List {
		text, isLine := strings.CutPrefix(comment.Text, "//")
		if !isLine {
			text = strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
		} else if isDirective(text) {
			continue
		}

		for line := range strings.Lines(text) {
			line = strings.TrimSpace(line)

			switch {
			case line == "" || strings.HasPrefix(line, rules.SuppressionMarker):
			case strings.HasPrefix(line, "Deprecated: "):
				return ""
			default:
				return line
			}
		}
	}

	return ""
}

// isDirective reports whether a comment, without its //, is for a tool, as ast.CommentGroup.Text does.
func isDirective(text string) bool {
	if strings.HasPrefix(text, "line ") || strings.HasPrefix(text, "extern ") || strings.HasPrefix(text, "export ") {
		return true
	}

	tool, rest, ok := strings.Cut(text, ":")

	return ok && tool != "" && rest != "" && isLowerWord(tool) && isLowerWord(rest[:1])
}

func isLowerWord(text string) bool {
	return strings.Trim(text, "abcdefghijklmnopqrstuvwxyz0123456789") == ""
}

// startsWith reports whether a comment starts with a name, and not with a longer one.
func startsWith(line, name string) bool {
	rest, ok := strings.CutPrefix(line, name)
	next, _ := utf8.DecodeRuneInString(rest)

	return ok && next != '_' && !unicode.IsLetter(next) && !unicode.IsDigit(next)
}

// What an exported name can be, as the config and the messages have it.
const (
	constant        = "constant"
	function        = "function"
	method          = "method"
	typ             = "type"
	variable        = "variable"
	interfaceMethod = "interface method"
)

// exported is a name that other packages can use, and the comment that says what it is for.
type exported struct {
	id   *ast.Ident
	kind string
	// owner is the type that has a method.
	owner string
	// line is the first one of the comment. One about several names, or at the end of a line, does not
	// need to start with this one: anyForm is set for it.
	line    string
	anyForm bool
	// values is the declaration of a constant or a variable, which can have more of them.
	values *ast.GenDecl
}

// name returns the name with that of its type.
func (e *exported) name() string {
	if e.owner == "" {
		return e.id.Name
	}

	return e.owner + "." + e.id.Name
}

// each calls visit with the exported names of a file, in order.
func each(file *ast.File, visit func(e exported)) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			kind := function
			if d.Recv != nil {
				kind = method
			}

			if d.Name.IsExported() {
				visit(exported{id: d.Name, kind: kind, owner: rules.ReceiverType(d), line: firstLine(d.Doc)})
			}
		case *ast.GenDecl:
			eachOf(d, visit)
		}
	}
}

// eachOf is each for the types, the constants or the variables of a declaration.
func eachOf(decl *ast.GenDecl, visit func(e exported)) {
	group := firstLine(decl.Doc)

	for _, spec := range decl.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if !s.Name.IsExported() {
				continue
			}

			own := firstLine(s.Doc)
			visit(exported{
				id: s.Name, kind: typ, line: cmp.Or(own, group), anyForm: own == "" && decl.Lparen.IsValid(),
			})

			if i, ok := s.Type.(*ast.InterfaceType); ok {
				eachMethod(s.Name.Name, i, visit)
			}
		case *ast.ValueSpec:
			for _, id := range s.Names {
				if !id.IsExported() {
					continue
				}

				e := exported{id: id, kind: variable, values: decl, line: cmp.Or(group, firstLine(s.Doc))}
				if decl.Tok == token.CONST {
					e.kind = constant
				}

				e.anyForm = group != "" && decl.Lparen.IsValid()

				if e.line == "" {
					e.line, e.anyForm = firstLine(s.Comment), true
				}

				visit(e)

				break // the comment is for all of them
			}
		}
	}
}

func eachMethod(owner string, i *ast.InterfaceType, visit func(e exported)) {
	for _, m := range i.Methods.List {
		for _, id := range m.Names {
			if id.IsExported() {
				visit(exported{id: id, kind: interfaceMethod, owner: owner, line: firstLine(m.Doc)})
			}
		}
	}
}
