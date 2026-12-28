package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// checkPositions checks that every node has Pos <= End, children lie inside
// the parent, and siblings do not overlap and come in order.
func checkPositions(t testing.TB, fset *source.FileSet, file *ast.File) {
	t.Helper()
	if err := positionsError(file); err != nil {
		t.Fatalf("%s: %v", file.Name, err)
	}
}

// checkEnds checks, in a file without errors, that a line of a block (a
// declaration, a member, a statement, a test's step or check, a screen's
// node, an app's line) ends where its code does: only a comment follows
// it on its line. The formatter keeps one with comments it cannot place
// as written, from Pos to End (format's addItem).
func checkEnds(t testing.TB, fset *source.FileSet, file *ast.File) {
	t.Helper()
	f := fset.File(file.Pos())
	src := f.Source()
	ast.Inspect(file, func(n ast.Node) bool {
		switch n.(type) {
		case ast.Decl, ast.Member, ast.Stmt, ast.TestStep, ast.ThenItem, ast.UINode, ast.AppItem, ast.PrimItem:
		default:
			return true
		}
		if n.End() <= n.Pos() {
			return true
		}
		line := f.Line(n.End() - 1)
		next := f.Pos(f.Size())
		if line < f.LineCount() {
			next = f.LineStart(line + 1)
		}
		rest := strings.TrimSpace(string(src[f.Offset(n.End()):f.Offset(next)]))
		_, on := n.(*ast.OnNode)
		switch {
		case rest == "" || rest[0] == '#':
		case rest[0] == '.': // a step checked: call.matches(…)
		case rest[0] == '@': // an annotation of several on a line: @language(en) @platforms(web)
		case on && (rest[0] == ')' || rest[0] == ','): // a node's on in its parentheses
		default:
			t.Errorf("%s:%d: %T ends before %q", file.Name, line, n, rest)
		}
		return true
	})
}

func positionsError(file *ast.File) (err error) {
	type frame struct {
		node    ast.Node
		lastEnd source.Pos
	}
	var stack []*frame
	ast.Inspect(file, func(n ast.Node) bool {
		if err != nil {
			return false
		}
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if _, ok := n.(*ast.CommentGroup); ok {
			return false // documentation lies outside the node
		}
		pos, end := n.Pos(), n.End()
		if !pos.IsValid() || end < pos {
			err = fmt.Errorf("%T: invalid range [%d, %d)", n, pos, end)
			return false
		}
		if len(stack) > 0 {
			parent := stack[len(stack)-1]
			if pos < parent.node.Pos() || end > parent.node.End() {
				err = fmt.Errorf("%T [%d, %d) outside parent %T [%d, %d)", n, pos, end, parent.node, parent.node.Pos(), parent.node.End())
				return false
			}
			// The recipient of a notification is written as its argument to:
			// it lies inside the call.
			if es, ok := parent.node.(*ast.ExprStmt); ok && n == ast.Node(es.To) {
				stack = append(stack, &frame{node: n})
				return true
			}
			if pos < parent.lastEnd {
				err = fmt.Errorf("%T [%d, %d) overlaps the previous sibling (end %d) in %T", n, pos, end, parent.lastEnd, parent.node)
				return false
			}
			parent.lastEnd = end
		}
		stack = append(stack, &frame{node: n})
		return true
	})
	return err
}
