package bytecode

import (
	"fmt"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// An aggregate search (plan 0047) is the built-in agg, its template the
// number Site.Method in Func.Aggs; agg.get reads key or aggregate number
// Site.Method of the group in argument 0. Programs without them keep
// format version 8: version 9 adds the templates after each function.

// FormatAggs is the format version of a program with aggregate searches.
const FormatAggs = 9

// Agg is an aggregate search template: expression nodes by number, the
// values the query computed in registers.
type Agg struct {
	Type     model.TypeRef
	Event    model.MethodRef // model.AllEvents: every event of the type
	Nodes    []AggNode
	Where    int32 // a node; -1: every row
	Keys     []int32
	KeyTypes []model.Type
	Aggs     []AggFn
	Having   int32 // a node; -1: every group
	Sort     []model.AggSortKey
	Page     uint32 // the PageRequest register or NoReg
	Limit    uint32 // the limit register or NoReg
	Totals   bool
	// Rollup is the rollup the search reads; "" — the type's events.
	Rollup string
	// Stream: the groups go to the call's sink as records of type Row, field
	// i from the group's value Shape[i] (-1: the field's default).
	Stream bool
	Row    model.TypeRef
	Shape  []int32
}

// AggNode is an expression node.
type AggNode struct {
	Op     model.AggOp
	Column string // AggColumn
	Reg    uint32 // AggValue: the register; NoReg otherwise
	Index  int32  // AggKey, AggAgg
	Args   []int32
}

// AggFn is an aggregate: its argument and condition nodes (-1 when none)
// and quantile's q register (NoReg when none).
type AggFn struct {
	Func    model.AggFunc
	Arg, If int32
	Q       uint32
	Kind    model.Kind // the argument's kind
	Result  model.Type // the aggregate's type
}

func (w *writer) aggs(list []Agg) {
	w.uint(uint64(len(list)))
	for _, a := range list {
		w.uint(uint64(a.Type))
		w.uint(uint64(a.Event))
		w.uint(uint64(len(a.Nodes)))
		for _, n := range a.Nodes {
			w.uint(uint64(n.Op))
			w.str(n.Column)
			w.uint(uint64(n.Reg))
			w.int(int64(n.Index))
			w.uint(uint64(len(n.Args)))
			for _, x := range n.Args {
				w.int(int64(x))
			}
		}
		w.int(int64(a.Where))
		w.uint(uint64(len(a.Keys)))
		for i, k := range a.Keys {
			w.int(int64(k))
			w.typ(&a.KeyTypes[i])
		}
		w.uint(uint64(len(a.Aggs)))
		for _, f := range a.Aggs {
			w.uint(uint64(f.Func))
			w.int(int64(f.Arg))
			w.int(int64(f.If))
			w.uint(uint64(f.Q))
			w.uint(uint64(f.Kind))
			w.typ(&f.Result)
		}
		w.int(int64(a.Having))
		w.uint(uint64(len(a.Sort)))
		for _, k := range a.Sort {
			w.bool(k.Agg)
			w.uint(uint64(k.Index))
			w.bool(k.Desc)
		}
		w.uint(uint64(a.Page))
		w.uint(uint64(a.Limit))
		w.bool(a.Totals)
		w.str(a.Rollup)
		w.bool(a.Stream)
		if a.Stream {
			w.uint(uint64(a.Row))
			w.uint(uint64(len(a.Shape)))
			for _, x := range a.Shape {
				w.int(int64(x))
			}
		}
	}
}

func (r *reader) aggs() []Agg {
	var out []Agg
	for range r.count(4) {
		a := Agg{Type: model.TypeRef(r.u32()), Event: model.MethodRef(r.u32())}
		for range r.count(4) {
			n := AggNode{Op: model.AggOp(r.u8()), Column: r.str(), Reg: r.u32(), Index: r.i32()}
			for range r.count(1) {
				n.Args = append(n.Args, r.i32())
			}
			a.Nodes = append(a.Nodes, n)
		}
		a.Where = r.i32()
		for range r.count(2) {
			a.Keys = append(a.Keys, r.i32())
			a.KeyTypes = append(a.KeyTypes, r.typ(0))
		}
		for range r.count(5) {
			a.Aggs = append(a.Aggs, AggFn{Func: model.AggFunc(r.u8()), Arg: r.i32(), If: r.i32(), Q: r.u32(), Kind: model.Kind(r.u8()), Result: r.typ(0)})
		}
		a.Having = r.i32()
		for range r.count(3) {
			a.Sort = append(a.Sort, model.AggSortKey{Agg: r.bool(), Index: int(r.u32()), Desc: r.bool()})
		}
		a.Page = r.u32()
		a.Limit = r.u32()
		a.Totals = r.bool()
		a.Rollup = r.str()
		if a.Stream = r.bool(); a.Stream {
			a.Row = model.TypeRef(r.u32())
			for range r.count(1) {
				a.Shape = append(a.Shape, r.i32())
			}
		}
		out = append(out, a)
	}
	return out
}

// verifyAgg checks a template: nodes, registers and sort keys in range.
func (v *verifier) verifyAgg(a *Agg) error {
	node := func(i int32, none bool) error {
		if i == -1 && none {
			return nil
		}
		if i < 0 || int(i) >= len(a.Nodes) {
			return fmt.Errorf("agg: no node %d", i)
		}
		return nil
	}
	for _, n := range a.Nodes {
		if !n.Op.Valid() {
			return fmt.Errorf("agg: unknown operation %d", n.Op)
		}
		for _, x := range n.Args {
			if err := node(x, false); err != nil {
				return err
			}
		}
		if n.Op == model.AggValue {
			if _, err := v.regType(n.Reg); err != nil {
				return err
			}
		}
	}
	for _, i := range append([]int32{a.Where, a.Having}, a.Keys...) {
		if err := node(i, true); err != nil {
			return err
		}
	}
	for _, f := range a.Aggs {
		if !f.Func.Valid() {
			return fmt.Errorf("agg: unknown aggregate %d", f.Func)
		}
		if err := node(f.Arg, true); err != nil {
			return err
		}
		if err := node(f.If, true); err != nil {
			return err
		}
	}
	for _, k := range a.Sort {
		if k.Agg && k.Index >= len(a.Aggs) || !k.Agg && k.Index >= len(a.Keys) {
			return fmt.Errorf("agg: a sort key out of range")
		}
	}
	return nil
}

// AggFuncs returns the numbers of agg and agg.get.
func AggFuncs() (agg, get int32) { return IntrinsicIndex("agg"), IntrinsicIndex("agg.get") }
