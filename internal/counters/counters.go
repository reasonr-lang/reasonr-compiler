// Package counters finds the counters of a model (plan 0032), with no
// syntax: the commutative events, which only add their parameters to
// numeric fields, and the blind writes, the commands that only raise them
// from their parameters and so read nothing. The schema marks them; the
// checks warn about a command that raises them and yet reads (W1280).
package counters

import (
	"slices"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Of reports whether d may have counters: an entity or an actor of its own.
func Of(d *types.Decl) bool {
	return (d.Kind == types.EntityDecl || d.Kind == types.ActorDecl) && d.Owner == nil
}

// Events are the commutative events of d by name: the fields each adds to.
func Events(d *types.Decl) map[string][]string {
	out := map[string][]string{}
	for _, m := range d.Methods {
		if m.Kind != types.Event {
			continue
		}
		if e, ok := m.Node.(*ast.EventDecl); ok {
			if fields, ok := Commutative(e, d); ok {
				out[m.Name] = fields
			}
		}
	}
	return out
}

// Commutative returns the fields event e adds to, if each of its
// statements is f = f ± (an expression of its parameters).
func Commutative(e *ast.EventDecl, d *types.Decl) ([]string, bool) {
	if e.Body == nil || len(e.Body.List) == 0 {
		return nil, false
	}
	params := names(e.Params)
	var fields []string
	for _, s := range e.Body.List {
		as, ok := s.(*ast.AssignStmt)
		if !ok {
			return nil, false
		}
		target, ok := as.Target.(*ast.Ident)
		if !ok {
			return nil, false
		}
		f := d.Field(target.Name)
		if f == nil || !numeric(f.Type) {
			return nil, false
		}
		bin, ok := as.Value.(*ast.BinaryExpr)
		if !ok || bin.Op != token.ADD && bin.Op != token.SUB {
			return nil, false
		}
		if x, ok := bin.X.(*ast.Ident); !ok || x.Name != target.Name || !Only(bin.Y, params) {
			return nil, false
		}
		if slices.Contains(fields, target.Name) {
			return nil, false // twice: the second reads the first
		}
		fields = append(fields, target.Name)
	}
	return fields, true
}

// Blind returns the fields command c adds to, if it is a blind write.
func Blind(c *ast.CommandDecl, events map[string][]string) ([]string, bool) {
	if c.Body == nil || len(c.Body.List) == 0 || c.Create.IsValid() {
		return nil, false
	}
	params := names(c.Params)
	var fields []string
	for _, s := range c.Body.List {
		es, ok := s.(*ast.ExprStmt)
		if !ok {
			return nil, false
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			return nil, false
		}
		fn, ok := call.Fun.(*ast.Ident)
		if !ok {
			return nil, false
		}
		ev, ok := events[fn.Name]
		if !ok {
			return nil, false
		}
		for _, a := range call.Args.Args {
			if !Only(a.Value, params) {
				return nil, false
			}
		}
		for _, f := range ev {
			if !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
		}
	}
	return fields, true
}

// ReadsOwn returns the counters command c adds to when it is not a blind
// write only because it reads them: every event of d it raises is
// commutative, and the only fields of d it reads are the counters it adds
// to (a cap: if count + n <= 100). It loads no other record.
func ReadsOwn(c *ast.CommandDecl, d *types.Decl, events map[string][]string) []string {
	if c.Body == nil || c.Create.IsValid() {
		return nil
	}
	local := names(c.Params)
	argNames := map[*ast.Ident]bool{}
	var added, read []string
	ok := true
	ast.Inspect(c.Body, func(n ast.Node) bool {
		if !ok {
			return false
		}
		switch n := n.(type) {
		case *ast.LetStmt:
			local[n.Name.Name] = true
		case *ast.Arg:
			if n.Name != nil {
				argNames[n.Name] = true
			}
		case *ast.BracketExpr, *ast.SearchExpr:
			ok = false // another record
		case *ast.CallExpr:
			fn, isIdent := n.Fun.(*ast.Ident)
			if !isIdent {
				return true
			}
			argNames[fn] = true
			m := d.Method(fn.Name)
			if m == nil || m.Kind != types.Event {
				ok = m == nil // a built-in call; a command or a query of d reads more
				return ok
			}
			ev, commutative := events[fn.Name]
			if !commutative {
				ok = false
				return false
			}
			for _, f := range ev {
				if !slices.Contains(added, f) {
					added = append(added, f)
				}
			}
		case *ast.Ident:
			if !argNames[n] && !local[n.Name] && d.Field(n.Name) != nil && !slices.Contains(read, n.Name) {
				read = append(read, n.Name)
			}
		}
		return true
	})
	if !ok || len(added) == 0 || len(read) == 0 {
		return nil
	}
	for _, f := range read {
		if !slices.Contains(added, f) {
			return nil // it reads the record's other fields: not a counter's own read
		}
	}
	return added
}

func names(l *ast.ParamList) map[string]bool {
	out := map[string]bool{}
	if l != nil {
		for _, p := range l.List {
			out[p.Name.Name] = true
		}
	}
	return out
}

// Only reports whether x reads only the names given and literals: no
// field, no call, no load.
func Only(x ast.Expr, names map[string]bool) bool {
	ok := true
	ast.Inspect(x, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if !names[n.Name] {
				ok = false
			}
		case *ast.CallExpr, *ast.BracketExpr, *ast.SearchExpr, *ast.SelectorExpr:
			ok = false
		}
		return ok
	})
	return ok
}

func numeric(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && (b.Kind == types.Int || b.Kind == types.Bigint || b.Kind == types.Float || b.Kind == types.Decimal)
}
