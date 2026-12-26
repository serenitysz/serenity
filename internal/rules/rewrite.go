package rules

import (
	"go/ast"
	"go/token"
	"reflect"
)

// MoveTo gives every token under node the position pos. Tokens that node does not have, such as
// the parentheses of an ungrouped declaration, stay absent.
func MoveTo(node ast.Node, pos token.Pos) {
	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil {
			return false
		}

		value := reflect.ValueOf(n).Elem()

		for i := range value.NumField() {
			if at, ok := value.Field(i).Addr().Interface().(*token.Pos); ok && at.IsValid() {
				*at = pos
			}
		}

		return true
	})
}

func ReplaceNode(parent ast.Node, oldNode, newNode ast.Node) bool {
	if parent == nil || oldNode == nil || newNode == nil {
		return false
	}

	if done, ok := replaceDirect(parent, oldNode, newNode); ok {
		return done
	}

	value := reflect.ValueOf(parent)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return false
	}

	return replaceInValue(value.Elem(), oldNode, newNode)
}

func replaceInValue(value reflect.Value, oldNode, newNode ast.Node) bool {
	if !value.IsValid() {
		return false
	}

	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return false
		}

		node, ok := value.Interface().(ast.Node)
		if !ok || node != oldNode {
			return false
		}

		replacement := reflect.ValueOf(newNode)
		if !replacement.Type().AssignableTo(value.Type()) {
			return false
		}

		value.Set(replacement)
		return true
	case reflect.Slice:
		for i := range value.Len() {
			entry := value.Index(i)
			if entry.Kind() != reflect.Interface || entry.IsNil() {
				continue
			}

			node, ok := entry.Interface().(ast.Node)
			if !ok || node != oldNode {
				continue
			}

			replacement := reflect.ValueOf(newNode)
			if !replacement.Type().AssignableTo(entry.Type()) {
				return false
			}

			entry.Set(replacement)
			return true
		}
	case reflect.Struct:
		for i := range value.NumField() {
			field := value.Field(i)
			if !field.CanSet() {
				continue
			}

			if replaceInValue(field, oldNode, newNode) {
				return true
			}
		}
	}

	return false
}

// replaceDirect handles the parents fixes meet most, without reflection. ok is false when it
// does not know the parent's type.
func replaceDirect(parent, oldNode, newNode ast.Node) (done, ok bool) {
	if stmt, isStmt := newNode.(ast.Stmt); isStmt {
		switch p := parent.(type) {
		case *ast.BlockStmt:
			return replaceInList(p.List, oldNode, stmt), true
		case *ast.CaseClause:
			return replaceInList(p.Body, oldNode, stmt), true
		case *ast.CommClause:
			return replaceInList(p.Body, oldNode, stmt), true
		case *ast.ForStmt:
			return replaceStmt(&p.Init, oldNode, stmt) || replaceStmt(&p.Post, oldNode, stmt), true
		case *ast.IfStmt:
			return replaceStmt(&p.Init, oldNode, stmt), true
		case *ast.LabeledStmt:
			return replaceStmt(&p.Stmt, oldNode, stmt), true
		}
	}

	return false, false
}

func replaceInList(list []ast.Stmt, oldNode ast.Node, newStmt ast.Stmt) bool {
	for i, s := range list {
		if s == oldNode {
			list[i] = newStmt
			return true
		}
	}

	return false
}

func replaceStmt(slot *ast.Stmt, oldNode ast.Node, newStmt ast.Stmt) bool {
	if *slot != nil && *slot == oldNode {
		*slot = newStmt
		return true
	}

	return false
}
