package vm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// The built-ins of an aggregate search (plan 0047).
var aggFunc, aggGetFunc = bytecode.AggFuncs()

// aggregate runs an aggregate search by its template: the expressions'
// values come from registers, the store computes the groups. The result
// is a list of groups (records of the keys, then the aggregates) or a page
// of them; the totals are a list of one group.
func (r *run) aggregate(f *bytecode.Func, s *bytecode.Site, regs []model.Value) (model.Value, error) {
	ae, ok := r.caps.(model.AnalyticsEnv)
	if !ok {
		return model.None, fmt.Errorf("%w: an aggregate search", ErrUnsupported)
	}
	if int(s.Method) >= len(f.Aggs) {
		return model.None, fmt.Errorf("%w: aggregate search template %d", ErrInternal, s.Method)
	}
	t := &f.Aggs[s.Method]
	nodes := make([]*model.AggExpr, len(t.Nodes))
	var node func(i int32) *model.AggExpr
	node = func(i int32) *model.AggExpr {
		if i < 0 {
			return nil
		}
		if nodes[i] != nil {
			return nodes[i]
		}
		n := &t.Nodes[i]
		e := &model.AggExpr{Op: n.Op, Column: n.Column, Index: int(n.Index)}
		if n.Op == model.AggValue {
			e.Value = regs[n.Reg]
		}
		for _, a := range n.Args {
			e.Args = append(e.Args, node(a))
		}
		nodes[i] = e
		return e
	}
	spec := &model.AggSpec{Type: t.Type, Event: t.Event, Where: node(t.Where), Having: node(t.Having), Sort: t.Sort, Totals: t.Totals, Cursor: model.None, KeyTypes: t.KeyTypes,
		Rollup: t.Rollup}
	for _, k := range t.Keys {
		spec.Keys = append(spec.Keys, node(k))
	}
	for _, a := range t.Aggs {
		fn := model.AggFn{Func: a.Func, Arg: node(a.Arg), If: node(a.If), Kind: a.Kind, Result: a.Result}
		if a.Q != bytecode.NoReg {
			fn.Q = regs[a.Q].Float()
			if fn.Q < 0 || fn.Q > 1 {
				return model.None, fmt.Errorf("%w: quantile %v outside 0…1", ErrLimit, fn.Q)
			}
		}
		spec.Aggs = append(spec.Aggs, fn)
	}
	if t.Page != bytecode.NoReg {
		pr := r.a.Elems(regs[t.Page])
		spec.Page, spec.Size, spec.Cursor = true, int(pr[0].Int()), pr[1]
		if spec.Size < 1 || spec.Size > maxPage {
			return model.None, fmt.Errorf("%w: page size %d", ErrLimit, spec.Size)
		}
	}
	if t.Limit != bytecode.NoReg {
		spec.Limit = int(regs[t.Limit].Int())
		if spec.Limit < 0 || spec.Limit > maxPage {
			return model.None, fmt.Errorf("%w: limit %d", ErrLimit, spec.Limit)
		}
	}
	if t.Stream {
		return r.aggregateStream(t, spec)
	}
	rows, err := ae.Aggregate(r.ctx, r.a, spec)
	if err != nil {
		return model.None, fmt.Errorf("Env.Aggregate: %w", err)
	}
	if rows.Groups.Kind != model.KindList {
		rows.Groups = r.a.End(model.KindList, 0, r.a.Mark())
	}
	if t.Totals && rows.Groups.Ref.Len != 1 {
		return model.None, fmt.Errorf("%w: the totals are %d groups", ErrInternal, rows.Groups.Ref.Len)
	}
	if !spec.Page {
		return rows.Groups, nil
	}
	m := r.a.Mark()
	r.a.Push(rows.Groups)
	r.a.Push(rows.Next)
	return r.a.End(model.KindPage, 0, m), nil
}

// aggGet reads key or aggregate n of a group.
func (r *run) aggGet(s *bytecode.Site, regs []model.Value) (model.Value, error) {
	g := regs[s.Args[0]]
	if g.Kind != model.KindRecord || int(s.Method) >= int(g.Ref.Len) {
		return model.None, fmt.Errorf("%w: column %d of a group", ErrInternal, s.Method)
	}
	return r.a.Elems(g)[s.Method], nil
}

// WeekIn is the ISO week's Monday of an instant in a zone, MonthIn the
// month's first day: the analytics' buckets (plan 0047).
func WeekIn(t time.Time) model.Value {
	d := t.AddDate(0, 0, -int(isoWeekday(t.Weekday())-1))
	return model.Date(d.Year(), d.Month(), d.Day())
}

// MonthIn is the first day of the month of an instant in its zone.
func MonthIn(t time.Time) model.Value { return model.Date(t.Year(), t.Month(), 1) }

// callerZone is the zone the caller's app sends; UTC when it sends none.
func (r *run) callerZone() model.Value {
	if z := r.caller.Zone; z != "" {
		return r.a.String(z)
	}
	return r.a.String("UTC")
}

// aggregateStream runs a stream's search (plan 0047): each group becomes an
// item of the template's Row, sent to the call's sink in the chunk's arena;
// without a sink (a test step) the items are the result, a list.
func (r *run) aggregateStream(t *bytecode.Agg, spec *model.AggSpec) (model.Value, error) {
	spec.Stream = true
	collect := r.stream == nil
	m := r.a.Mark()
	item := func(ga *model.Arena, g model.Value) model.Value {
		elems := ga.Elems(g)
		im := ga.Mark()
		for _, si := range t.Shape {
			if si < 0 || int(si) >= len(elems) {
				ga.Push(model.None)
				continue
			}
			ga.Push(elems[si])
		}
		return ga.End(model.KindRecord, t.Row, im)
	}
	emit := func(ga *model.Arena, g model.Value) error {
		it := item(ga, g)
		if collect {
			r.a.Push(r.a.Copy(ga, it))
			return nil
		}
		return r.stream(ga, it)
	}
	var err error
	if se, ok := r.caps.(model.StreamEnv); ok {
		err = se.AggregateStream(r.ctx, r.a, spec, emit)
	} else {
		var rows model.AggRows
		rows, err = r.caps.(model.AnalyticsEnv).Aggregate(r.ctx, r.a, spec)
		if err == nil && rows.Groups.Kind == model.KindList {
			for _, g := range r.a.Elems(rows.Groups) {
				if err = emit(r.a, g); err != nil {
					break
				}
			}
		}
	}
	if err != nil {
		r.a.Drop(m)
		return model.None, fmt.Errorf("Env.AggregateStream: %w", err)
	}
	return r.a.End(model.KindList, 0, m), nil
}

// Rollups builds the templates of the program's rollups (A7): each
// rollup:<Name> function runs against an env that keeps the search it
// asks for, the keys' and measures' row-free values computed in arena a.
func (m *Machine) Rollups(ctx context.Context, a *model.Arena) ([]model.RollupSpec, error) {
	var out []model.RollupSpec
	for i := range m.prog.Funcs {
		f := &m.prog.Funcs[i]
		name, ok := strings.CutPrefix(f.Name, "rollup:")
		if !ok {
			continue
		}
		env := &rollupEnv{}
		r := m.start(ctx, env, model.Caller{Kind: model.CallerMigration}, a, time.Now())
		_, err := r.call(int32(i), nil, frame{})
		if err == nil && env.spec == nil {
			err = fmt.Errorf("no template")
		}
		if err == nil {
			// The template's values outlive the run: into a, whose static
			// part is the program's constants.
			a.SetStatic(m.static)
			copySpec(a, r.a, env.spec)
		}
		r.finish()
		if err != nil {
			return nil, fmt.Errorf("rollup %s: %w", name, err)
		}
		out = append(out, model.RollupSpec{Name: name, Spec: env.spec, Names: rollupNames(m.schema, name)})
	}
	return out, nil
}

func rollupNames(s *model.Schema, name string) []string {
	for _, r := range s.Rollups {
		if r.Name == name {
			names := append([]string(nil), r.Keys...)
			for _, ms := range r.Measures {
				names = append(names, ms.Name)
			}
			return names
		}
	}
	return nil
}

// rollupEnv keeps the search a rollup's function asks for.
type rollupEnv struct {
	spec *model.AggSpec
}

func (e *rollupEnv) Load(context.Context, *model.Arena, model.TypeRef, model.Value) (model.Record, uint64, bool, error) {
	return model.Record{}, 0, false, fmt.Errorf("%w: a rollup reads no record", ErrUnsupported)
}

func (e *rollupEnv) Find(context.Context, *model.Arena, *model.FindSpec) (model.Rows, error) {
	return model.Rows{}, fmt.Errorf("%w: a rollup searches no record", ErrUnsupported)
}

func (e *rollupEnv) NewID(context.Context, *model.Arena, model.TypeRef) (model.Value, error) {
	return model.None, fmt.Errorf("%w: a rollup issues no identifier", ErrUnsupported)
}

func (e *rollupEnv) Aggregate(_ context.Context, a *model.Arena, s *model.AggSpec) (model.AggRows, error) {
	e.spec = s
	return model.AggRows{Groups: a.End(model.KindList, 0, a.Mark()), Next: model.None}, nil
}

// copySpec copies a template's values from arena src into a.
func copySpec(a, src *model.Arena, s *model.AggSpec) {
	seen := map[*model.AggExpr]bool{}
	var walk func(e *model.AggExpr)
	walk = func(e *model.AggExpr) {
		if e == nil || seen[e] {
			return
		}
		seen[e] = true
		if e.Op == model.AggValue {
			e.Value = a.Copy(src, e.Value)
		}
		for _, x := range e.Args {
			walk(x)
		}
	}
	walk(s.Where)
	walk(s.Having)
	for _, k := range s.Keys {
		walk(k)
	}
	for i := range s.Aggs {
		walk(s.Aggs[i].Arg)
		walk(s.Aggs[i].If)
	}
	s.Cursor = model.None
}
