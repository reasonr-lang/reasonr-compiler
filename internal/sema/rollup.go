package sema

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Rollups (plan 0047, A7): aggregates kept per group of a type's events as
// the rows come — the counters a model kept by hand, kept by the engine.
// A rollup is read by name: [RidesByDay].where(…).group(…).select(…), its
// columns its keys and its measures; a re-grouping adds counts and sums,
// takes the least of minimums and the greatest of maximums, merges distinct
// counts.

// Rollup is a checked rollup.
type Rollup struct {
	Decl *ast.RollupDecl
	// Name is the full name: the bounded context's, then the rollup's.
	Name string
	// Search is the rollup as an aggregate search of its source: its keys
	// and its measures' aggregates, in order.
	Search *AggSearch
}

// rollupMeasures are the aggregates a rollup keeps: the others do not
// merge (avg is a sum over a count, a quantile is not kept).
var rollupMeasures = map[string]bool{"count": true, "sum": true, "min": true, "max": true, "countDistinct": true}

// checkRollups checks the rollups before the bodies that read them.
func (c *checker) checkRollups(decls []ast.Decl) {
	for _, d := range decls {
		rd, ok := d.(*ast.RollupDecl)
		if !ok {
			continue
		}
		name := rd.Name.Name
		if cx := c.prog.Context(rd); cx != "" {
			name = cx + "." + name
		}
		if c.info.Rollups == nil {
			c.info.Rollups = map[string]*Rollup{}
		}
		if _, dup := c.info.Rollups[name]; dup || c.info.Decls[name] != nil {
			c.bag.Add(diag.E1701, rangeOf(rd.Name), name, diag.Message{Format: "the name %s is taken", Args: []any{name}})
			continue
		}
		r := &Rollup{Decl: rd, Name: name}
		c.info.Rollups[name] = r
		x := &ast.SearchExpr{Lbrack: rd.Rollup, Type: rd.Type, Event: rd.Event, Rbrack: rd.Event.End(), Agg: true, EndPos: rd.EndPos}
		s := (&body{c: c}).aggSourceOf(x)
		if s == nil {
			continue
		}
		r.Search = s
		b := c.newBody(ctxQuery, s.Decl, nil)
		b.agg = &aggState{s: s, phase: aggRows}
		if c.info.AggSearches == nil {
			c.info.AggSearches = map[*ast.SearchExpr]*AggSearch{}
			c.info.AggCalls = map[*ast.CallExpr]*AggCall{}
		}
		if len(rd.Keys) == 0 {
			c.bag.Add(diag.E1706, rangeOf(rd.Name), diag.Message{Format: "a rollup keeps its aggregates per group: group key expr, …"})
		}
		seen := map[string]bool{}
		for _, k := range rd.Keys {
			t := b.expr(k.Value, nil)
			b.computable(k.Value)
			if !types.IsInvalid(t) && !groupable(t) {
				c.bag.Add(diag.E1702, rangeOf(k.Value), c.quote(k.Value), diag.Message{Format: "a group key is a scalar: a number, a string, a date or a time, an enumeration value or an identifier"})
			}
			if seen[k.Name.Name] {
				c.bag.Add(diag.E1705, rangeOf(k.Name), diag.Message{Format: "the name %s is given twice", Args: []any{k.Name.Name}})
			}
			seen[k.Name.Name] = true
			s.Keys = append(s.Keys, &AggKey{Name: k.Name.Name, Expr: k.Value, Type: t, Index: len(s.Keys)})
		}
		b.agg.phase = aggGroups
		for _, m := range rd.Measures {
			call, ok := m.Value.(*ast.CallExpr)
			fun, _ := func() (*ast.Ident, bool) {
				if !ok {
					return nil, false
				}
				id, ok := call.Fun.(*ast.Ident)
				return id, ok
			}()
			if fun == nil || !isAggregateCall(call) || !rollupMeasures[fun.Name] {
				c.bag.Add(diag.E1705, rangeOf(m.Value), diag.Message{Format: "a rollup keeps count, sum, min, max and countDistinct: an average is a sum over a count, a quantile is read from the rows"})
				continue
			}
			if seen[m.Name.Name] {
				c.bag.Add(diag.E1705, rangeOf(m.Name), diag.Message{Format: "the name %s is given twice", Args: []any{m.Name.Name}})
			}
			seen[m.Name.Name] = true
			c.info.Calls[call] = &Call{Kind: CallBuiltin, Builtin: "aggregate"}
			b.setType(call, b.aggregate(call, fun))
		}
		s.Totals = false
	}
}

// aggSourceOf resolves a rollup's source as a search's.
func (b *body) aggSourceOf(x *ast.SearchExpr) *AggSearch { return b.aggSource(x) }

// rollupSource is a search of a rollup by name: its columns are its keys
// and its measures.
func (b *body) rollupSource(x *ast.SearchExpr, r *Rollup) *AggSearch {
	if r.Search == nil {
		return nil
	}
	s := &AggSearch{Decl: r.Search.Decl, Rollup: r, Columns: map[string]*AggColumn{}}
	for _, k := range r.Search.Keys {
		s.Columns[k.Name] = &AggColumn{Name: k.Name, Type: k.Type}
	}
	for i, m := range r.Decl.Measures {
		if i >= len(r.Search.Aggs) {
			break
		}
		s.Columns[m.Name.Name] = &AggColumn{Name: m.Name.Name, Type: r.Search.Aggs[i].Type, Measure: r.Search.Aggs[i].Fn}
	}
	return s
}

// rollupAggregate checks an aggregate over a rollup's measure: counts and
// sums add up, a minimum takes the least, a maximum the greatest, distinct
// counts merge.
func (b *body) rollupAggregate(a *AggCall) {
	s := b.agg.s
	if s.Rollup == nil {
		return
	}
	measure := ""
	if id, ok := a.Arg.(*ast.Ident); ok {
		if col := s.Columns[id.Name]; col != nil {
			measure = col.Measure
		}
	}
	ok := false
	switch a.Fn {
	case "count":
		ok = a.Arg == nil // the groups of the rollup
	case "sum":
		ok = measure == "count" || measure == "sum"
	case "min", "max":
		ok = measure == a.Fn
	case "countDistinct":
		ok = measure == "countDistinct"
	}
	if !ok {
		b.c.bag.Add(diag.E1705, rangeOf(a.Call), diag.Message{Format: "over a rollup, sum adds its counts and sums, min and max take its minimums and maximums, countDistinct merges its distinct counts: name the measure, sum(rides)"})
	}
}

// rollup returns a rollup by its name: full, or short in its context.
func (c *checker) rollup(name string) *Rollup {
	if r := c.info.Rollups[name]; r != nil {
		return r
	}
	var found *Rollup
	for full, r := range c.info.Rollups {
		if len(full) > len(name) && full[len(full)-len(name)-1:] == "."+name {
			found = r
		}
	}
	return found
}
