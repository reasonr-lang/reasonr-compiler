package module

import (
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
)

// screenOps applies an extension's operations on a base screen's elements
// (plan 0068): hide, move, label, readonly. The screen is a copy; the
// lines on the way to an element are copies too.
func (mg *merger) screenOps(d *ast.ExtendDecl, b *ast.ScreenDecl) {
	key := mg.p.key(d, d.Name.Name)
	s := mg.screens[key]
	if s == nil {
		cp := *b
		s = &cp
		mg.screens[key] = s
		mg.p.Decls[mg.byName[key]] = s
	}
	for _, m := range d.Members {
		op, ok := m.(*ast.ScreenOp)
		if !ok {
			mg.bag.Add(diag.E1018, memberRange(m), b.Name.Name, "a screen's extension holds hide, move, label and readonly; its lines go to a slot: extend "+b.Name.Name+".slot")
			continue
		}
		at, ok := mg.element(s, b.Name.Name, op.Target)
		if !ok {
			continue
		}
		switch op.Op.Name {
		case "hide":
			s.Nodes = editAt(s.Nodes, at, func(list []ast.UINode, i int) []ast.UINode {
				return append(append([]ast.UINode(nil), list[:i]...), list[i+1:]...)
			})
		case "label":
			s.Nodes = editAt(s.Nodes, at, func(list []ast.UINode, i int) []ast.UINode {
				out := append([]ast.UINode(nil), list...)
				switch n := list[i].(type) {
				case *ast.PrimNode:
					cp := *n
					cp.Label = op.Label
					out[i] = &cp
				case *ast.FieldNode:
					cp := *n
					cp.Label = op.Label
					out[i] = &cp
				}
				return out
			})
		case "readonly":
			if _, field := nodeAt(s.Nodes, at).(*ast.FieldNode); !field {
				mg.bag.Add(diag.E1018, rangeOf(op.Target[len(op.Target)-1]), b.Name.Name, "readonly is for a field of a form: "+pathText(op.Target)+" is not one")
				continue
			}
			s.Nodes = editAt(s.Nodes, at, func(list []ast.UINode, i int) []ast.UINode {
				out := append([]ast.UINode(nil), list...)
				cp := *list[i].(*ast.FieldNode)
				cp.ReadOnly = op.Op.Pos()
				out[i] = &cp
				return out
			})
		case "move":
			other, ok := mg.element(s, b.Name.Name, op.Other)
			if !ok {
				continue
			}
			if len(other) != len(at) || !sameParent(at, other) {
				mg.bag.Add(diag.E1018, rangeOf(op.Other[len(op.Other)-1]), b.Name.Name,
					"move keeps an element in its part: "+pathText(op.Target)+" and "+pathText(op.Other)+" are in different ones")
				continue
			}
			from, to := at[len(at)-1], other[len(other)-1]
			after := op.Where.Name == "after"
			s.Nodes = editAt(s.Nodes, at, func(list []ast.UINode, i int) []ast.UINode {
				moved := list[from]
				rest := append(append([]ast.UINode(nil), list[:from]...), list[from+1:]...)
				j := to
				if from < to {
					j--
				}
				if after {
					j++
				}
				return append(rest[:j], append([]ast.UINode{moved}, rest[j:]...)...)
			})
		}
	}
}

// element finds the one line a path names on screen s: its address, the
// index of each line on the way; it reports E1018 for none or several.
func (mg *merger) element(s *ast.ScreenDecl, screen string, path []*ast.Ident) ([]int, bool) {
	var found [][]int
	var walk func(nodes []ast.UINode, at []int, rest []*ast.Ident)
	walk = func(nodes []ast.UINode, at []int, rest []*ast.Ident) {
		for i, n := range nodes {
			here := append(append([]int(nil), at...), i)
			if names(n, rest[0].Name) {
				if len(rest) == 1 {
					found = append(found, here)
				} else {
					walk(childrenOf(n), here, rest[1:])
				}
				continue
			}
			walk(childrenOf(n), here, rest)
		}
	}
	walk(s.Nodes, nil, path)
	last := path[len(path)-1]
	switch len(found) {
	case 0:
		mg.bag.Add(diag.E1018, rangeOf(last), screen, "it has no "+pathText(path)+": name a command a line calls, a field or a part")
		return nil, false
	case 1:
		return found[0], true
	}
	mg.bag.Add(diag.E1018, rangeOf(last), screen, "it has "+strconv.Itoa(len(found))+" lines of "+pathText(path)+": name the part or the slot it is in, Part."+last.Name)
	return nil, false
}

// names reports whether a layout line is the element name: a line that
// calls or reads a method of that name, a part, a slot or a field.
func names(n ast.UINode, name string) bool {
	switch n := n.(type) {
	case *ast.PrimNode:
		if n.Binding != nil && n.Binding.Method != nil {
			return n.Binding.Method.Name == name
		}
		return n.Name.Name == name || slotOf(n) == name
	case *ast.FieldNode:
		return n.Name.Name == name
	case *ast.SlotNode:
		return n.Name.Name == name
	}
	return false
}

func childrenOf(n ast.UINode) []ast.UINode {
	switch n := n.(type) {
	case *ast.PrimNode:
		return n.Children
	case *ast.FieldNode:
		return n.Children
	case *ast.SlotNode:
		return n.Children
	}
	return nil
}

func withChildren(n ast.UINode, kids []ast.UINode) ast.UINode {
	switch n := n.(type) {
	case *ast.PrimNode:
		cp := *n
		cp.Children = kids
		return &cp
	case *ast.FieldNode:
		cp := *n
		cp.Children = kids
		return &cp
	case *ast.SlotNode:
		cp := *n
		cp.Children = kids
		return &cp
	}
	return n
}

// editAt returns nodes with the list holding the line at address at
// replaced by f's, copying the lines on the way.
func editAt(nodes []ast.UINode, at []int, f func(list []ast.UINode, i int) []ast.UINode) []ast.UINode {
	if len(at) == 1 {
		return f(nodes, at[0])
	}
	out := append([]ast.UINode(nil), nodes...)
	n := nodes[at[0]]
	out[at[0]] = withChildren(n, editAt(childrenOf(n), at[1:], f))
	return out
}

func nodeAt(nodes []ast.UINode, at []int) ast.UINode {
	n := nodes[at[0]]
	for _, i := range at[1:] {
		n = childrenOf(n)[i]
	}
	return n
}

func sameParent(a, b []int) bool {
	for i := 0; i < len(a)-1; i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func pathText(path []*ast.Ident) string {
	var parts []string
	for _, id := range path {
		parts = append(parts, id.Name)
	}
	return strings.Join(parts, ".")
}
