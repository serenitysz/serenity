package correctness

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

type AmbiguousReturnRule struct {
	Severity   rules.Severity
	MaxAllowed int
}

func (r *AmbiguousReturnRule) Name() string {
	return "ambiguous-return"
}

func (r *AmbiguousReturnRule) Targets() []ast.Node {
	return []ast.Node{(*ast.FuncDecl)(nil)}
}

func (r *AmbiguousReturnRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	fn := node.(*ast.FuncDecl)

	if fn.Type.Results == nil {
		return
	}

	results := fn.Type.Results.List

	if len(results) <= 1 {
		return
	}

	// Results are few, so a slice in declaration order beats a map, and reporting the first
	// type over the limit keeps the message the same from run to run.
	keys := make([]string, 0, len(results))
	counts := make([]int, 0, len(results))

	for _, field := range results {
		if len(field.Names) > 0 {
			return
		}

		key, ok := typeKey(field.Type)
		if !ok {
			continue
		}

		i := indexOf(keys, key)
		if i < 0 {
			keys = append(keys, key)
			counts = append(counts, 0)
			i = len(keys) - 1
		}

		counts[i]++
	}

	for i, typ := range keys {
		if counts[i] > r.MaxAllowed && !isAllowedDuplicateReturn(typ) {
			runner.Report(fn.Type.Results.Pos(), rules.Issue{
				ArgStr1:  rules.PackContext2(fn.Name.Name, typ),
				ArgInt1:  uint32(counts[i]),
				ArgInt2:  uint32(r.MaxAllowed),
				ID:       rules.AmbiguousReturnID,
				Severity: r.Severity,
			})

			return
		}
	}
}

func indexOf(keys []string, key string) int {
	for i, k := range keys {
		if k == key {
			return i
		}
	}

	return -1
}

// typeKey spells a result type the way it is written, so two results share a key only when
// they have the same type. ok is false for types it cannot compare by their text, such as
// struct and interface literals with members: those never count as duplicates.
func typeKey(expr ast.Expr) (key string, ok bool) {
	var b strings.Builder
	if !writeType(&b, expr) {
		return "", false
	}

	return b.String(), true
}

func writeType(b *strings.Builder, expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.Ident:
		b.WriteString(t.Name)
	case *ast.BasicLit:
		b.WriteString(t.Value)
	case *ast.SelectorExpr:
		if !writeType(b, t.X) {
			return false
		}
		b.WriteByte('.')
		b.WriteString(t.Sel.Name)
	case *ast.ParenExpr:
		return writeType(b, t.X)
	case *ast.StarExpr:
		b.WriteByte('*')
		return writeType(b, t.X)
	case *ast.Ellipsis:
		b.WriteString("...")
		return writeType(b, t.Elt)
	case *ast.ArrayType:
		b.WriteByte('[')
		if t.Len != nil && !writeType(b, t.Len) {
			return false
		}
		b.WriteByte(']')
		return writeType(b, t.Elt)
	case *ast.MapType:
		b.WriteString("map[")
		if !writeType(b, t.Key) {
			return false
		}
		b.WriteByte(']')
		return writeType(b, t.Value)
	case *ast.ChanType:
		b.WriteString(chanPrefix(t.Dir))
		return writeType(b, t.Value)
	case *ast.IndexExpr:
		return writeTypeArgs(b, t.X, []ast.Expr{t.Index})
	case *ast.IndexListExpr:
		return writeTypeArgs(b, t.X, t.Indices)
	case *ast.FuncType:
		b.WriteString("func")
		return writeFields(b, t.Params) && writeFields(b, t.Results)
	case *ast.InterfaceType:
		if t.Methods != nil && len(t.Methods.List) > 0 {
			return false
		}
		b.WriteString("interface{}")
	case *ast.StructType:
		if t.Fields != nil && len(t.Fields.List) > 0 {
			return false
		}
		b.WriteString("struct{}")
	default:
		return false
	}

	return true
}

func chanPrefix(dir ast.ChanDir) string {
	switch dir {
	case ast.RECV:
		return "<-chan "
	case ast.SEND:
		return "chan<- "
	default:
		return "chan "
	}
}

func writeTypeArgs(b *strings.Builder, generic ast.Expr, args []ast.Expr) bool {
	if !writeType(b, generic) {
		return false
	}

	b.WriteByte('[')
	for i, arg := range args {
		if i > 0 {
			b.WriteString(", ")
		}
		if !writeType(b, arg) {
			return false
		}
	}
	b.WriteByte(']')

	return true
}

// writeFields writes a parameter or result list by its types only, as (int, string).
func writeFields(b *strings.Builder, fields *ast.FieldList) bool {
	b.WriteByte('(')
	if fields != nil {
		first := true
		for _, field := range fields.List {
			for range max(1, len(field.Names)) {
				if !first {
					b.WriteString(", ")
				}
				first = false
				if !writeType(b, field.Type) {
					return false
				}
			}
		}
	}
	b.WriteByte(')')

	return true
}

func isAllowedDuplicateReturn(typ string) bool {
	return typ == "error"
}
