package lower

import (
	"sort"
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// An aggregate search (plan 0047) lowers to agg, a template the store
// computes: its expressions over a row or a group become nodes, and what
// reads no column is computed by the query first and passed as an operand.
// The store's groups come back as records of the keys, then the
// aggregates; the select loop builds the query's values from them with
// agg.get.

// aggGroup is the group the select being lowered reads.
type aggGroup struct {
	row ir.Operand
	s   *sema.AggSearch
}

// groupRow is the IR type of a store's group: an unnamed record.
var groupRow = &ir.Type{Kind: ir.TCaller}

var aggBinary = map[token.Kind]string{
	token.ADD: "+", token.SUB: "-", token.MUL: "*", token.QUO: "/",
	token.EQ: "==", token.NE: "!=", token.LT: "<", token.LE: "<=", token.GT: ">", token.GE: ">=",
	token.AND: "&&", token.OR: "||", token.COALESCE: "??",
}

func (f *fn) aggSearch(x *ast.SearchExpr) ir.Operand {
	s := f.l.info.AggSearches[x]
	if s == nil {
		panic("lower: the aggregate search is not checked")
	}
	spec := &ir.AggSpec{Type: s.Decl.Name, Where: -1, Having: -1, Page: ir.NoOperand, Limit: ir.NoOperand, Totals: s.Totals}
	if s.Event != nil {
		spec.Event = s.Event.Name
	}
	if s.Rollup != nil {
		spec.Rollup = s.Rollup.Name
	}
	if x.Where != nil {
		spec.Where = f.aggNode(spec, s, x.Where)
	}
	for _, k := range s.Keys {
		spec.Keys = append(spec.Keys, f.aggNode(spec, s, k.Expr))
		spec.KeyTypes = append(spec.KeyTypes, irType(k.Type))
	}
	for _, a := range s.Aggs {
		fn := ir.AggFn{Func: a.Fn, Arg: -1, If: -1, Q: ir.NoOperand, Result: irType(a.Type)}
		if a.Arg != nil {
			fn.Arg = f.aggNode(spec, s, a.Arg)
			fn.Type = irType(types.Unwrap(f.typeOf(a.Arg)))
		}
		if a.If != nil {
			fn.If = f.aggNode(spec, s, a.If)
		}
		if a.Q != nil {
			fn.Q = f.expr(a.Q)
		}
		spec.Aggs = append(spec.Aggs, fn)
	}
	if x.Having != nil {
		spec.Having = f.aggNode(spec, s, x.Having)
	}
	for _, k := range x.Sort {
		if k.Path != nil {
			name := k.Path.Elems[0].Name
			for _, key := range s.Keys {
				if key.Name == name {
					spec.Sort = append(spec.Sort, ir.AggSort{Index: key.Index, Desc: k.Desc()})
				}
			}
			continue
		}
		a := f.l.info.AggCalls[k.Expr.(*ast.CallExpr)]
		spec.Sort = append(spec.Sort, ir.AggSort{Agg: true, Index: a.Index, Desc: k.Desc()})
	}
	if x.Page != nil {
		spec.Page = f.expr(x.Page)
	}
	if x.Limit != nil {
		spec.Limit = f.expr(x.Limit)
	}
	if s.Stream {
		// The items go to the call's sink as the store reads the groups.
		spec.Stream, spec.Row, spec.Shape = true, s.Row.Name, s.Shape
		return f.value(irType(f.typeOf(x)), ir.Instr{Op: ir.OpAgg, Agg: spec})
	}
	found := &ir.Type{Kind: ir.TList, Elem: groupRow}
	if x.Page != nil {
		found = &ir.Type{Kind: ir.TPage, Elem: groupRow}
	}
	rows := f.value(found, ir.Instr{Op: ir.OpAgg, Agg: spec})
	items := rows
	if x.Page != nil {
		items = f.value(&ir.Type{Kind: ir.TList, Elem: groupRow}, ir.Instr{Op: ir.OpIntrinsic, Sym: "page.items", Args: []ir.Operand{rows}})
	}
	elem := irType(f.typeOf(x.Select))
	if s.Totals {
		// The totals: the store's single group, the select over it.
		row := f.value(groupRow, ir.Instr{Op: ir.OpGet, Args: []ir.Operand{items, f.konst(intConst(0))}})
		f.groups = append(f.groups, aggGroup{row: row, s: s})
		v := f.expr(x.Select)
		f.groups = f.groups[:len(f.groups)-1]
		return f.retype(v, elem)
	}
	acc := f.temp(&ir.Type{Kind: ir.TList, Elem: elem})
	f.emit(ir.Instr{Op: ir.OpCollList, Dst: acc})
	n := f.value(ir.Basic(ir.TInt), ir.Instr{Op: ir.OpLen, Args: []ir.Operand{items}})
	i := f.temp(ir.Basic(ir.TInt))
	f.emit(ir.Instr{Op: ir.OpMove, Dst: i, Args: []ir.Operand{f.konst(intConst(0))}})
	head, body, exit := f.newBlock(), f.newBlock(), f.newBlock()
	f.jmp(head)
	f.setBlock(head)
	f.emit(ir.Instr{Op: ir.OpLoopGuard})
	c := f.value(ir.Basic(ir.TBool), ir.Instr{Op: ir.MustLookup("lt.i64"), Args: []ir.Operand{ir.SlotOp(i), n}})
	f.br(c, body, exit)
	f.setBlock(body)
	row := f.value(groupRow, ir.Instr{Op: ir.OpGet, Args: []ir.Operand{items, ir.SlotOp(i)}})
	f.groups = append(f.groups, aggGroup{row: row, s: s})
	v := f.retype(f.expr(x.Select), elem)
	f.groups = f.groups[:len(f.groups)-1]
	f.emit(ir.Instr{Op: ir.OpAppend, Dst: acc, Args: []ir.Operand{ir.SlotOp(acc), v}})
	f.emit(ir.Instr{Op: ir.MustLookup("add.i64"), Dst: i, Args: []ir.Operand{ir.SlotOp(i), f.konst(intConst(1))}})
	f.jmp(head)
	f.setBlock(exit)
	if x.Page == nil {
		return ir.SlotOp(acc)
	}
	return f.value(irType(f.typeOf(x)), ir.Instr{Op: ir.OpPageWith, Args: []ir.Operand{rows, ir.SlotOp(acc)}})
}

// aggGet reads a group key or an aggregate of the group the select reads.
func (f *fn) aggGet(t types.Type, index int) ir.Operand {
	g := f.groups[len(f.groups)-1]
	return f.value(irType(t), ir.Instr{Op: ir.OpAggGet, Sym: strconv.Itoa(index), Args: []ir.Operand{g.row}})
}

// aggKey reads a group key by name.
func (f *fn) aggKey(id *ast.Ident) ir.Operand {
	g := f.groups[len(f.groups)-1]
	for _, k := range g.s.Keys {
		if k.Name == id.Name {
			return f.aggGet(f.typeOf(id), k.Index)
		}
	}
	panic("lower: no group key " + id.Name)
}

// aggCall reads an aggregate of the group: after the keys.
func (f *fn) aggCall(x *ast.CallExpr, a *sema.AggCall) ir.Operand {
	g := f.groups[len(f.groups)-1]
	return f.aggGet(f.typeOf(x), len(g.s.Keys)+a.Index)
}

// aggNode adds the nodes of an expression over a row or a group and
// returns the root's number.
func (f *fn) aggNode(spec *ir.AggSpec, s *sema.AggSearch, x ast.Expr) int {
	add := func(n ir.AggNode) int {
		spec.Nodes = append(spec.Nodes, n)
		return len(spec.Nodes) - 1
	}
	if f.aggFree(x) {
		return add(ir.AggNode{Op: "value", Value: f.expr(x)})
	}
	if path := sema.ColumnPath(f.l.info, x); strings.Contains(path, ".") {
		return add(ir.AggNode{Op: "column", Column: path})
	}
	switch e := x.(type) {
	case *ast.Ident:
		switch o := f.l.info.Uses[e]; o.Kind {
		case sema.ObjAggColumn:
			return add(ir.AggNode{Op: "column", Column: o.Name})
		case sema.ObjAggKey:
			for _, k := range s.Keys {
				if k.Name == o.Name {
					return add(ir.AggNode{Op: "key", Index: k.Index})
				}
			}
		}
	case *ast.ParenExpr:
		return f.aggNode(spec, s, e.X)
	case *ast.UnaryExpr:
		op := "!"
		if e.Op == token.SUB {
			op = "neg"
		}
		return add(ir.AggNode{Op: op, Args: []int{f.aggNode(spec, s, e.X)}})
	case *ast.BinaryExpr:
		if op, ok := aggBinary[e.Op]; ok {
			l, r := f.aggNode(spec, s, e.X), f.aggNode(spec, s, e.Y)
			return add(ir.AggNode{Op: op, Args: []int{l, r}})
		}
	case *ast.InExpr:
		l, r := f.aggNode(spec, s, e.X), f.aggNode(spec, s, e.Y)
		n := add(ir.AggNode{Op: "in", Args: []int{l, r}})
		if e.Not {
			n = add(ir.AggNode{Op: "!", Args: []int{n}})
		}
		return n
	case *ast.IsNoneExpr:
		n := add(ir.AggNode{Op: "isNone", Args: []int{f.aggNode(spec, s, e.X)}})
		if e.Not {
			n = add(ir.AggNode{Op: "!", Args: []int{n}})
		}
		return n
	case *ast.CallExpr:
		if a := f.l.info.AggCalls[e]; a != nil {
			return add(ir.AggNode{Op: "agg", Index: a.Index})
		}
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			t := f.aggNode(spec, s, sel.X)
			z := f.aggNode(spec, s, e.Args.Args[0].Value)
			return add(ir.AggNode{Op: sel.Sel.Name, Args: []int{t, z}})
		}
		return add(ir.AggNode{Op: "string", Args: []int{f.aggNode(spec, s, e.Args.Args[0].Value)}})
	}
	panic("lower: an expression the stores do not compute")
}

// aggFree reports whether x reads no column, key or aggregate: the query
// computes it.
func (f *fn) aggFree(x ast.Expr) bool {
	free := true
	ast.Inspect(x, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.Ident:
			if o := f.l.info.Uses[e]; o != nil && (o.Kind == sema.ObjAggColumn || o.Kind == sema.ObjAggKey) {
				free = false
			}
		case *ast.CallExpr:
			if f.l.info.AggCalls[e] != nil {
				free = false
			}
		}
		return free
	})
	return free
}

// retype moves v into a slot of type t when its slot has another (an
// optional select field given a value).
func (f *fn) retype(v ir.Operand, t *ir.Type) ir.Operand {
	if v.IsConst() || f.typeOfOperand(v).Equal(t) {
		return v
	}
	return f.value(t, ir.Instr{Op: ir.OpMove, Args: []ir.Operand{v}})
}

// rollups lowers each rollup (A7) to a function rollup:<Name> that holds
// its template: the source's keys and the measures' aggregates. The engine
// reads the template from the program and keeps the groups as the rows
// come; nothing calls the function.
func (l *lowerer) rollups() {
	names := make([]string, 0, len(l.info.Rollups))
	for name, r := range l.info.Rollups {
		if r.Search != nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		r := l.info.Rollups[name]
		s := r.Search
		f := l.newFn(ir.FuncMigration, "rollup:"+name, nil, nil)
		spec := &ir.AggSpec{Type: s.Decl.Name, Where: -1, Having: -1, Page: ir.NoOperand, Limit: ir.NoOperand}
		if s.Event != nil {
			spec.Event = s.Event.Name
		}
		for _, k := range s.Keys {
			spec.Keys = append(spec.Keys, f.aggNode(spec, s, k.Expr))
			spec.KeyTypes = append(spec.KeyTypes, irType(k.Type))
		}
		for _, a := range s.Aggs {
			fn := ir.AggFn{Func: a.Fn, Arg: -1, If: -1, Q: ir.NoOperand, Result: irType(a.Type)}
			if a.Arg != nil {
				fn.Arg = f.aggNode(spec, s, a.Arg)
				fn.Type = irType(types.Unwrap(f.typeOf(a.Arg)))
			}
			if a.If != nil {
				fn.If = f.aggNode(spec, s, a.If)
			}
			spec.Aggs = append(spec.Aggs, fn)
		}
		f.value(&ir.Type{Kind: ir.TList, Elem: groupRow}, ir.Instr{Op: ir.OpAgg, Agg: spec})
		l.finish(f)
	}
}
