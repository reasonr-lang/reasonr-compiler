package lower

import (
	"fmt"

	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// queryExts lowers an extension's additions to the base's lists (compiler
// plan 0068) and applies each to its query's function; one whose function
// the program does not have — the base's, of a package — stays in
// Extends for linking.
func (l *lowerer) queryExts() {
	for _, iq := range l.p.InQueries {
		d := l.info.Decls[l.p.Context(iq.Type)+"."+iq.Type.Name.Name]
		if d == nil {
			d = l.info.Decls[iq.Type.Name.Name]
		}
		if d == nil {
			panic("lower: no type " + iq.Type.Name.Name)
		}
		m := d.Method(iq.Query.Name.Name)
		if m == nil {
			panic("lower: no query " + iq.Query.Name.Name)
		}
		f := l.newFn(ir.FuncQuery, d.Name+"."+m.Name, d, m.Params)
		x := &ir.QueryExt{Target: f.f.Name, Type: d.Name, Params: append([]ir.Slot(nil), f.f.Slots...)}
		if sr := l.searches[iq.Search]; sr != nil {
			for _, c := range sr.Conds {
				var v ir.Operand
				if c.Value == nil {
					v = f.konst(ir.Const{Type: ir.Optional(irType(types.Unwrap(pathType(d, c.Path)))), None: true})
				} else {
					v = f.expr(c.Value)
				}
				x.Where = append(x.Where, ir.Cond{Path: c.Path, Op: condOps[c.Op], Value: v, Optional: c.Optional})
			}
		}
		if n := len(f.f.Blocks[0].Instrs); n > 0 {
			panic(fmt.Sprintf("lower: the conditions of in %s compute %d values", m.Name, n))
		}
		x.Consts = f.f.Consts
		if iq.Decl.Sorts != nil {
			x.BaseSorts = len(iq.Query.Sorts.Sorts) - len(iq.Decl.Sorts.Sorts)
			for i, o := range iq.Decl.Sorts.Sorts {
				x.Sorts = append(x.Sorts, ir.SortChoice{Index: iq.Indexes[i], Keys: sortKeys(o.Keys)})
			}
		}
		if len(iq.Decl.Select) > 0 {
			if v, ok := types.Unwrap(rowOf(m.Result)).(*types.Value); ok {
				x.Row = v.Decl.Name
				for _, id := range iq.Decl.Select {
					if fd := d.Field(id.Name); fd != nil {
						x.Columns = append(x.Columns, ir.Column{Name: id.Name, Field: id.Name, Type: irType(fd.Type)})
					}
				}
			}
		}
		if bf := l.out.Func(ir.FuncQuery, x.Target); bf != nil {
			if err := ir.ApplyQueryExt(bf, x); err != nil {
				panic("lower: " + err.Error())
			}
			continue
		}
		l.out.Extends = append(l.out.Extends, x)
	}
}

// rowOf is the row type of a list's result: V of page<V> or list<V>.
func rowOf(t types.Type) types.Type {
	switch t := t.(type) {
	case *types.Page:
		return t.Elem
	case *types.List:
		return t.Elem
	}
	return t
}
