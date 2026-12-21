package check

import (
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/counters"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Counters checks the counters (plans 0032, 0049): a command that adds to
// a counter and reads it is not a blind write (W1280); a sharded counter
// (@sharded(n)) is added to only by blind writes (E1281).
var Counters = &Analyzer{
	Name:  "counters",
	Doc:   "counters that read themselves, sharded counters",
	Codes: []diag.Code{"W1280", "E1281"},
	Run:   runCounters,
}

// maxShards is the largest @sharded(n): a read sums every row.
const maxShards = 64

func runCounters(pass *Pass) any {
	for _, d := range pass.Info.DeclList {
		if d.Node == nil {
			continue
		}
		if f := pass.Program.FileAt(d.Node.Pos()); f == nil || f.Dep != "" {
			continue // a dependency's: only its authors can change it
		}
		sharded(pass, d)
		if !counters.Of(d) {
			continue
		}
		events := counters.Events(d)
		if len(events) == 0 {
			continue
		}
		for _, m := range d.Methods {
			c, ok := m.Node.(*ast.CommandDecl)
			if !ok || m.Kind != types.Command {
				continue
			}
			if _, blind := counters.Blind(c, events); blind {
				continue
			}
			if fields := counters.ReadsOwn(c, d, events); len(fields) > 0 {
				pass.Report(diag.W1280, rangeOf(c.Name), d.Name+"."+c.Name.Name, strings.Join(fields, ", "))
			}
		}
	}
	return nil
}

// sharded checks the @sharded fields of d: a numeric field of an entity or
// an actor, not sensitive, not an index key, that only commutative events
// change and only blind writes raise; a read sums its rows, so a write
// that sets it, or a command that reads it to add, would lose what the
// other rows hold.
func sharded(pass *Pass, d *types.Decl) {
	var fields []*types.Var
	for _, f := range d.Fields {
		fd, ok := f.Node.(*ast.FieldDecl)
		if !ok || fd.Sharded == nil {
			continue
		}
		bad := func(msg string) { pass.Report(diag.E1281, rangeOf(fd.Sharded), f.Name, msg) }
		lit := fd.Sharded.Args.Args[0].Value.(*ast.BasicLit)
		n, err := strconv.Atoi(strings.ReplaceAll(lit.Raw, "_", ""))
		switch {
		case !counters.Of(d):
			bad("a counter of an entity or an actor of its own is sharded")
		case err != nil || n < 2 || n > maxShards:
			bad("its rows are 2 to " + strconv.Itoa(maxShards))
		case !numericType(f.Type):
			bad("a counter is int, bigint, decimal or float")
		case f.Personal:
			bad("a sensitive value is sealed: no store adds to it")
		case isIndexKey(d, f.Name):
			bad("a sum of rows is no index key")
		case fd.Default != nil:
			bad("a sharded counter starts at zero, its rows' sum")
		default:
			fields = append(fields, f)
		}
	}
	if len(fields) == 0 {
		return
	}
	events := counters.Events(d)
	for _, f := range fields {
		for _, m := range d.Methods {
			switch n := m.Node.(type) {
			case *ast.EventDecl:
				if _, commutative := events[m.Name]; !commutative && assigns(n, f.Name) {
					pass.Report(diag.E1281, rangeOf(n.Name), f.Name, "event "+m.Name+" sets it; only events that add their parameters change a sharded counter")
				}
			case *ast.CommandDecl:
				if _, blind := counters.Blind(n, events); !blind && raises(n, d, events, f.Name) {
					pass.Report(diag.E1281, rangeOf(n.Name), f.Name, "command "+m.Name+" reads besides adding to it; only commands that add their parameters, and read nothing, add to a sharded counter")
				}
			}
		}
	}
}

// assigns reports whether event e assigns field.
func assigns(e *ast.EventDecl, field string) bool {
	if e.Body == nil {
		return false
	}
	found := false
	ast.Inspect(e.Body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			if id, ok := as.Target.(*ast.Ident); ok && id.Name == field {
				found = true
			}
		}
		return !found
	})
	return found
}

// raises reports whether command c raises an event of d that adds to field.
func raises(c *ast.CommandDecl, d *types.Decl, events map[string][]string, field string) bool {
	if c.Body == nil {
		return false
	}
	found := false
	ast.Inspect(c.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if fn, ok := call.Fun.(*ast.Ident); ok {
				for _, f := range events[fn.Name] {
					if f == field && d.Method(fn.Name) != nil {
						found = true
					}
				}
			}
		}
		return !found
	})
	return found
}

func isIndexKey(d *types.Decl, field string) bool {
	for _, ix := range d.Indexes {
		for _, k := range ix.Node.Keys {
			if len(k.Path.Elems) > 0 && k.Path.Elems[0].Name == field {
				return true
			}
		}
	}
	return false
}

func numericType(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && (b.Kind == types.Int || b.Kind == types.Bigint || b.Kind == types.Float || b.Kind == types.Decimal)
}
