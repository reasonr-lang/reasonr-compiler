package codegen

import (
	"fmt"

	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// aggOps are the expression operations by their IR names.
var aggOps = func() map[string]model.AggOp {
	m := map[string]model.AggOp{}
	for op := model.AggOp(0); op.Valid(); op++ {
		m[op.String()] = op
	}
	return m
}()

// agg adds an aggregate search template (plan 0047) and returns its number.
func (fg *fgen) agg(spec *ir.AggSpec) (uint32, error) {
	g := fg.g
	t, err := g.typeRef(spec.Type)
	if err != nil {
		return 0, err
	}
	ti := g.schema.Type(t)
	out := bytecode.Agg{Type: t, Event: model.AllEvents, Where: int32(spec.Where), Having: int32(spec.Having),
		Page: fg.reg(spec.Page), Limit: fg.reg(spec.Limit), Totals: spec.Totals, Rollup: spec.Rollup}
	if spec.Event != "" {
		m := ti.Method(spec.Event)
		if m == nil {
			return 0, fmt.Errorf("%s has no event %s", spec.Type, spec.Event)
		}
		out.Event = m.Ref
	}
	for _, n := range spec.Nodes {
		op, ok := aggOps[n.Op]
		if !ok {
			return 0, fmt.Errorf("agg: unknown operation %q", n.Op)
		}
		bn := bytecode.AggNode{Op: op, Column: n.Column, Reg: bytecode.NoReg, Index: int32(n.Index)}
		if op == model.AggValue {
			bn.Reg = fg.reg(n.Value)
		}
		for _, a := range n.Args {
			bn.Args = append(bn.Args, int32(a))
		}
		out.Nodes = append(out.Nodes, bn)
	}
	for i, k := range spec.Keys {
		out.Keys = append(out.Keys, int32(k))
		kt, err := g.typ(spec.KeyTypes[i])
		if err != nil {
			return 0, err
		}
		out.KeyTypes = append(out.KeyTypes, kt)
	}
	for _, a := range spec.Aggs {
		fn, ok := model.AggFuncByName(a.Func)
		if !ok {
			return 0, fmt.Errorf("agg: unknown aggregate %q", a.Func)
		}
		rt, err := g.typ(a.Result)
		if err != nil {
			return 0, err
		}
		ba := bytecode.AggFn{Func: fn, Arg: int32(a.Arg), If: int32(a.If), Q: fg.reg(a.Q), Result: rt}
		if a.Type != nil {
			k, err := g.typ(a.Type)
			if err != nil {
				return 0, err
			}
			ba.Kind = k.Kind
		}
		out.Aggs = append(out.Aggs, ba)
	}
	for _, k := range spec.Sort {
		out.Sort = append(out.Sort, model.AggSortKey{Agg: k.Agg, Index: k.Index, Desc: k.Desc})
	}
	if spec.Stream {
		out.Stream = true
		if out.Row, err = g.typeRef(spec.Row); err != nil {
			return 0, err
		}
		for _, x := range spec.Shape {
			out.Shape = append(out.Shape, int32(x))
		}
	}
	fg.out.Aggs = append(fg.out.Aggs, out)
	return uint32(len(fg.out.Aggs) - 1), nil
}
