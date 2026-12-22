// Package agg computes aggregate searches over analytics rows in memory
// (plan 0047): the reference every store's result is compared with. A row
// is an event of an entity; the columns are the event's fields and the
// row's own id, event and committedAt. Every aggregate is exact.
package agg

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/dec"
)

// Row is an analytics row: an event of an entity in the arena of its
// store.
type Row struct {
	Type     model.TypeRef // the entity's type: a store may keep several types' rows together
	Event    model.MethodRef
	ID       model.Value
	At       time.Time // the time of the unit of work
	Position int64
	Seq      int
	Args     []model.Value // the event's arguments in its parameters' order; sensitive ones none
	// By is who made the event's unit of work (plan 0049): the column
	// committedBy; "" — not kept.
	By string
}

// ErrLimit: a result past the limits of an answer.
var ErrLimit = errors.New("agg: limit")

// Compute runs spec over rows (each in arena ra) into arena a: the groups,
// sorted and paged as the spec says.
func Compute(a *model.Arena, s *model.Schema, spec *model.AggSpec, ra *model.Arena, rows func(yield func(*Row) bool)) (model.AggRows, error) {
	return compute(a, s, spec, ra, rows, false, nil)
}

func compute(a *model.Arena, s *model.Schema, spec *model.AggSpec, ra *model.Arena, rows func(yield func(*Row) bool), sets bool, named map[string]int) (model.AggRows, error) {
	ti := s.Type(spec.Type)
	if ti == nil {
		return model.AggRows{}, fmt.Errorf("agg: no type %d", spec.Type)
	}
	c := &computer{a: a, ra: ra, s: s, ti: ti, groups: map[string]*group{}, sets: sets, named: named}
	c.columns(spec)
	if spec.Totals {
		c.group(nil)
	}
	var err error
	rows(func(r *Row) bool {
		if r.Type != spec.Type {
			return true
		}
		if named == nil && spec.Event != model.AllEvents && r.Event != spec.Event {
			return true
		}
		if named == nil && spec.Event == model.AllEvents && (int(r.Event) >= len(ti.Methods) || ti.Methods[r.Event].Kind != model.MethodEvent) {
			return true
		}
		c.row = r
		if spec.Where != nil {
			v, e := c.eval(spec.Where)
			if e != nil {
				err = e
				return false
			}
			if !truth(v) {
				return true
			}
		}
		keys := make([]model.Value, len(spec.Keys))
		for i, k := range spec.Keys {
			v, e := c.eval(k)
			if e != nil {
				err = e
				return false
			}
			keys[i] = v
		}
		g := c.group(keys)
		for i := range spec.Aggs {
			if e := c.add(g, i, &spec.Aggs[i]); e != nil {
				err = e
				return false
			}
		}
		return true
	})
	if err != nil {
		return model.AggRows{}, err
	}
	c.row = nil
	var out []*group
	for _, g := range c.order {
		g.values = make([]model.Value, len(spec.Aggs))
		for i := range spec.Aggs {
			g.values[i] = c.result(g, i, &spec.Aggs[i])
		}
		if spec.Having != nil {
			c.cur = g
			v, e := c.eval(spec.Having)
			if e != nil {
				return model.AggRows{}, e
			}
			if !truth(v) {
				continue
			}
		}
		out = append(out, g)
	}
	c.cur = nil
	slices.SortStableFunc(out, func(x, y *group) int {
		for _, k := range spec.Sort {
			vx, vy := x.keys, y.keys
			if k.Agg {
				vx, vy = x.values, y.values
			}
			if r := order(a, vx[k.Index], vy[k.Index], k.Desc); r != 0 {
				return r
			}
		}
		for i := range x.keys {
			if r := order(a, x.keys[i], y.keys[i], false); r != 0 {
				return r
			}
		}
		return 0
	})
	from := 0
	if spec.Page && spec.Cursor.Kind == model.KindString {
		n, err := strconv.Atoi(strings.TrimPrefix(a.Text(spec.Cursor), "o:"))
		if err != nil || n < 0 {
			return model.AggRows{}, fmt.Errorf("agg: an invalid cursor")
		}
		from = min(n, len(out))
	}
	size := len(out) - from
	switch {
	case spec.Page:
		size = min(size, spec.Size)
	case spec.Limit > 0:
		size = min(size, spec.Limit)
	case !spec.Totals && !spec.Stream && size > 100:
		return model.AggRows{}, fmt.Errorf("%w: %d groups, at most 100 in an answer", ErrLimit, size)
	}
	next := model.None
	if spec.Page && from+size < len(out) {
		next = a.String("o:" + strconv.Itoa(from+size))
	}
	m := a.Mark()
	for _, g := range out[from : from+size] {
		gm := a.Mark()
		for _, k := range g.keys {
			a.Push(k)
		}
		for _, v := range g.values {
			a.Push(v)
		}
		a.Push(a.End(model.KindRecord, spec.Type, gm))
	}
	return model.AggRows{Groups: a.End(model.KindList, 0, m), Next: next}, nil
}

type group struct {
	keys   []model.Value
	values []model.Value
	states []state
}

// state is an aggregate's running value.
type state struct {
	n        int64
	i        int64
	f        float64
	d        dec.Dec
	v        model.Value // min, max
	set      bool
	distinct map[string]bool
	all      []model.Value // quantile
}

type computer struct {
	// sets: countDistinct keeps its values, a list (a rollup's groups); a
	// list it counts is counted by its values (a rollup read).
	sets bool
	// named are a rollup's columns by name, over its groups' values.
	named  map[string]int
	a, ra  *model.Arena
	s      *model.Schema
	ti     *model.TypeInfo
	row    *Row
	cur    *group             // the group .having reads
	cols   map[string][][]int // by column, by event: the parameter's number, then a value object's fields; nil — the event has none
	groups map[string]*group
	order  []*group
	nagg   int
}

// columns maps the columns the spec reads to each event's parameter.
func (c *computer) columns(spec *model.AggSpec) {
	c.nagg = len(spec.Aggs)
	c.cols = map[string][][]int{}
	var walk func(e *model.AggExpr)
	walk = func(e *model.AggExpr) {
		if e == nil {
			return
		}
		if e.Op == model.AggColumn && c.cols[e.Column] == nil {
			path := strings.Split(e.Column, ".")
			idx := make([][]int, len(c.ti.Methods))
			for i := range c.ti.Methods {
				for j, p := range c.ti.Methods[i].Params {
					if p.Name == path[0] {
						idx[i] = c.fieldPath(j, p.Type, path[1:])
					}
				}
			}
			c.cols[e.Column] = idx
		}
		for _, x := range e.Args {
			walk(x)
		}
	}
	walk(spec.Where)
	for _, k := range spec.Keys {
		walk(k)
	}
	for _, f := range spec.Aggs {
		walk(f.Arg)
		walk(f.If)
	}
}

func (c *computer) group(keys []model.Value) *group {
	k := keyString(c.a, keys)
	g := c.groups[k]
	if g == nil {
		g = &group{keys: keys, states: make([]state, c.nagg)}
		c.groups[k] = g
		c.order = append(c.order, g)
	}
	return g
}

// column is a row's column, copied into the output's arena: every value
// eval works on lives there.
func (c *computer) column(name string) model.Value {
	switch name {
	case "id":
		return c.a.Copy(c.ra, c.row.ID)
	case "event":
		return c.a.String(c.ti.Methods[c.row.Event].Name)
	case "committedAt":
		return model.Timestamp(c.row.At)
	case "committedBy":
		if c.row.By == "" {
			return model.None
		}
		return c.a.String(c.row.By)
	}
	if c.named != nil {
		i, ok := c.named[name]
		if !ok || i >= len(c.row.Args) {
			return model.None
		}
		return c.a.Copy(c.ra, c.row.Args[i])
	}
	idx := c.cols[name]
	if idx == nil || int(c.row.Event) >= len(idx) || idx[c.row.Event] == nil || idx[c.row.Event][0] >= len(c.row.Args) {
		return model.None
	}
	path := idx[c.row.Event]
	v := c.row.Args[path[0]]

	for _, f := range path[1:] {
		if v.Kind != model.KindRecord || f >= int(v.Ref.Len) {
			return model.None // an optional value object that is none
		}
		v = c.ra.Elems(v)[f]
	}
	return c.a.Copy(c.ra, v)
}

// fieldPath is the parameter's number, then the field numbers of a value
// object's path; nil when a name is not there.
func (c *computer) fieldPath(param int, t model.Type, names []string) []int {
	out := []int{param}
	for _, n := range names {
		vt := c.s.Type(t.Ref)
		if t.Kind != model.KindRecord || vt == nil {
			return nil
		}
		found := false
		for k, f := range vt.Fields {
			if f.Name == n {
				out, t, found = append(out, k), f.Type, true
				break
			}
		}
		if !found {
			return nil
		}
	}
	return out
}

// add counts a row in an aggregate of its group.
func (c *computer) add(g *group, i int, f *model.AggFn) error {
	if f.If != nil {
		v, err := c.eval(f.If)
		if err != nil {
			return err
		}
		if !truth(v) {
			return nil
		}
	}
	st := &g.states[i]
	if f.Func == model.AggCount {
		st.n++
		return nil
	}
	v, err := c.eval(f.Arg)
	if err != nil {
		return err
	}
	if v.Kind == model.KindNone {
		return nil
	}
	switch f.Func {
	case model.AggSum, model.AggAvg:
		st.n++
		switch v.Kind {
		case model.KindInt, model.KindBigint, model.KindDuration:
			st.i += int64(v.Lo)
		case model.KindFloat:
			st.f += v.Float()
		case model.KindDecimal:
			d, ok := st.d.Add(v.Decimal())
			if !ok {
				return fmt.Errorf("%w: a decimal sum overflows", ErrLimit)
			}
			st.d = d
		}
	case model.AggMin, model.AggMax:
		if !st.set || f.Func == model.AggMin && c.compare(v, st.v) < 0 || f.Func == model.AggMax && c.compare(v, st.v) > 0 {
			st.v, st.set = v, true
		}
	case model.AggCountDistinct:
		if st.distinct == nil {
			st.distinct = map[string]bool{}
			st.all = st.all[:0]
		}
		vals := []model.Value{v}
		if v.Kind == model.KindList && c.named != nil {
			vals = c.a.Elems(v) // a rollup's distinct values
		}
		for _, x := range vals {
			k := keyString(c.a, []model.Value{x})
			if !st.distinct[k] {
				st.distinct[k] = true
				if c.sets {
					st.all = append(st.all, x)
				}
			}
		}
	case model.AggQuantile:
		st.all = append(st.all, v)
	}
	return nil
}

// result is an aggregate's value in its group.
func (c *computer) result(g *group, i int, f *model.AggFn) model.Value {
	st := &g.states[i]
	kind := f.Kind
	switch f.Func {
	case model.AggCount:
		return model.Int(st.n)
	case model.AggCountDistinct:
		if c.sets {
			return c.a.List(st.all...)
		}
		return model.Int(int64(len(st.distinct)))
	case model.AggSum:
		return sumValue(kind, st)
	case model.AggAvg:
		if st.n == 0 {
			return model.None
		}
		switch kind {
		case model.KindDecimal:
			q, _ := st.d.Quo(dec.FromInt(st.n))
			return model.Decimal(q)
		case model.KindDuration:
			return model.Duration(time.Duration(st.i / st.n))
		case model.KindFloat:
			return model.Float(st.f / float64(st.n))
		}
		return model.Float(float64(st.i) / float64(st.n))
	case model.AggMin, model.AggMax:
		if !st.set {
			return model.None
		}
		return st.v
	case model.AggQuantile:
		if len(st.all) == 0 {
			return model.None
		}
		slices.SortFunc(st.all, func(x, y model.Value) int { return c.a.Compare(x, y) })
		// percentile_disc: the first value whose cumulative share reaches q.
		k := int(math.Ceil(f.Q*float64(len(st.all)))) - 1
		return st.all[max(0, min(k, len(st.all)-1))]
	}
	return model.None
}

func sumValue(kind model.Kind, st *state) model.Value {
	switch kind {
	case model.KindInt:
		return model.Int(st.i)
	case model.KindBigint:
		return model.Bigint(st.i)
	case model.KindDuration:
		return model.Duration(time.Duration(st.i))
	case model.KindFloat:
		return model.Float(st.f)
	case model.KindDecimal:
		return model.Decimal(st.d)
	}
	return model.Int(st.i)
}

// eval computes an expression over the current row or group. A value
// lives in the row's arena or the output's: eval works on both by kind.
func (c *computer) eval(e *model.AggExpr) (model.Value, error) {
	switch e.Op {
	case model.AggColumn:
		return c.column(e.Column), nil
	case model.AggValue:
		return e.Value, nil
	case model.AggKey:
		return c.cur.keys[e.Index], nil
	case model.AggAgg:
		return c.cur.values[e.Index], nil
	}
	args := make([]model.Value, len(e.Args))
	for i, x := range e.Args {
		v, err := c.eval(x)
		if err != nil {
			return model.None, err
		}
		args[i] = v
		// && and || stop early.
		if i == 0 && (e.Op == model.AggAnd && v.Kind == model.KindBool && !v.Bool() || e.Op == model.AggOr && truth(v)) {
			return v, nil
		}
	}
	x := args[0]
	switch e.Op {
	case model.AggNot:
		if x.Kind == model.KindNone {
			return model.None, nil
		}
		return model.Bool(!x.Bool()), nil
	case model.AggNeg:
		return neg(x), nil
	case model.AggIsNone:
		return model.Bool(x.Kind == model.KindNone), nil
	case model.AggString:
		return c.a.String(text(c, x)), nil
	case model.AggDateIn, model.AggHourIn, model.AggWeekIn, model.AggMonthIn:
		if x.Kind == model.KindNone {
			return model.None, nil
		}
		loc, err := time.LoadLocation(c.text(args[1]))
		if err != nil {
			return model.None, fmt.Errorf("agg: zone: %w", err)
		}
		t := x.Timestamp().In(loc)
		switch e.Op {
		case model.AggDateIn:
			return model.Date(t.Year(), t.Month(), t.Day()), nil
		case model.AggHourIn:
			return model.Int(int64(t.Hour())), nil
		case model.AggWeekIn:
			wd := int(t.Weekday())
			if wd == 0 {
				wd = 7
			}
			d := t.AddDate(0, 0, 1-wd)
			return model.Date(d.Year(), d.Month(), d.Day()), nil
		}
		return model.Date(t.Year(), t.Month(), 1), nil
	}
	y := args[1]
	switch e.Op {
	case model.AggCoalesce:
		if x.Kind != model.KindNone {
			return x, nil
		}
		return y, nil
	case model.AggAnd, model.AggOr:
		// Three-valued, as a store's SQL: none && true is none (not
		// true), none && false is false; none || false is none.
		if x.Kind == model.KindNone || y.Kind == model.KindNone {
			if e.Op == model.AggAnd && y.Kind == model.KindBool && !y.Bool() || e.Op == model.AggOr && truth(y) {
				return y, nil
			}
			return model.None, nil
		}
		return y, nil
	case model.AggIn:
		if x.Kind == model.KindNone {
			return model.Bool(false), nil
		}
		for _, item := range c.elems(y) {
			if c.equal(x, item) {
				return model.Bool(true), nil
			}
		}
		return model.Bool(false), nil
	}
	if x.Kind == model.KindNone || y.Kind == model.KindNone {
		return model.None, nil // a comparison or arithmetic with none is none: not true
	}
	switch e.Op {
	case model.AggEq:
		return model.Bool(c.equal(x, y)), nil
	case model.AggNe:
		return model.Bool(!c.equal(x, y)), nil
	case model.AggLt, model.AggLe, model.AggGt, model.AggGe:
		r := c.compare(x, y)
		switch e.Op {
		case model.AggLt:
			return model.Bool(r < 0), nil
		case model.AggLe:
			return model.Bool(r <= 0), nil
		case model.AggGt:
			return model.Bool(r > 0), nil
		}
		return model.Bool(r >= 0), nil
	}
	return arith(c, e.Op, x, y)
}

func truth(v model.Value) bool { return v.Kind == model.KindBool && v.Bool() }

func (c *computer) data(v model.Value) []byte { return c.a.Data(v) }

func (c *computer) text(v model.Value) string { return string(c.data(v)) }

func (c *computer) elems(v model.Value) []model.Value {
	if v.Kind != model.KindList && v.Kind != model.KindSet {
		return nil
	}
	return c.a.Elems(v)
}

func (c *computer) equal(x, y model.Value) bool { return c.compare(x, y) == 0 && x.Kind == y.Kind }

// compare orders two values; an int and a decimal by value.
func (c *computer) compare(x, y model.Value) int {
	if x.Kind != y.Kind {
		// int and decimal compare by value
		if fx, ok := number(x); ok {
			if fy, ok := number(y); ok {
				return fx.Cmp(fy)
			}
		}
		return cmp.Compare(x.Kind, y.Kind)
	}
	return model.Compare(c.a, x, c.a, y)
}

func number(v model.Value) (dec.Dec, bool) {
	switch v.Kind {
	case model.KindInt, model.KindBigint:
		return dec.FromInt(int64(v.Lo)), true
	case model.KindDecimal:
		return v.Decimal(), true
	}
	return dec.Dec{}, false
}

func neg(x model.Value) model.Value {
	switch x.Kind {
	case model.KindInt:
		return model.Int(-x.Int())
	case model.KindBigint:
		return model.Bigint(-x.Int())
	case model.KindFloat:
		return model.Float(-x.Float())
	case model.KindDecimal:
		return model.Decimal(x.Decimal().Neg())
	case model.KindDuration:
		return model.Duration(-x.Duration())
	}
	return model.None
}

func arith(c *computer, op model.AggOp, x, y model.Value) (model.Value, error) {
	if x.Kind == model.KindString && y.Kind == model.KindString && op == model.AggAdd {
		return c.a.String(c.text(x) + c.text(y)), nil
	}
	if x.Kind == model.KindDecimal || y.Kind == model.KindDecimal {
		dx, okx := number(x)
		dy, oky := number(y)
		if !okx || !oky {
			return model.None, fmt.Errorf("agg: %s of %s and %s", op, x.Kind, y.Kind)
		}
		var r dec.Dec
		ok := true
		switch op {
		case model.AggAdd:
			r, ok = dx.Add(dy)
		case model.AggSub:
			r, ok = dx.Sub(dy)
		case model.AggMul:
			r, ok = dx.Mul(dy)
		case model.AggDiv:
			if dy.IsZero() {
				return model.None, nil
			}
			r, ok = dx.Quo(dy)
		}
		if !ok {
			return model.None, fmt.Errorf("%w: a decimal overflows", ErrLimit)
		}
		return model.Decimal(r), nil
	}
	if x.Kind == model.KindFloat || y.Kind == model.KindFloat {
		fx, fy := float(x), float(y)
		switch op {
		case model.AggAdd:
			return model.Float(fx + fy), nil
		case model.AggSub:
			return model.Float(fx - fy), nil
		case model.AggMul:
			return model.Float(fx * fy), nil
		}
		if fy == 0 {
			return model.None, nil
		}
		return model.Float(fx / fy), nil
	}
	if x.Kind == model.KindTimestamp && y.Kind == model.KindTimestamp && op == model.AggSub {
		return model.Duration(x.Timestamp().Sub(y.Timestamp())), nil
	}
	if x.Kind == model.KindTimestamp && y.Kind == model.KindDuration {
		d := y.Duration()
		if op == model.AggSub {
			d = -d
		}
		return model.Timestamp(x.Timestamp().Add(d)), nil
	}
	ix, iy := int64(x.Lo), int64(y.Lo)
	var r int64
	switch op {
	case model.AggAdd:
		r = ix + iy
	case model.AggSub:
		r = ix - iy
	case model.AggMul:
		r = ix * iy
	case model.AggDiv:
		if iy == 0 {
			return model.None, nil
		}
		r = ix / iy
	}
	kind := x.Kind
	if kind == model.KindDuration || y.Kind == model.KindDuration {
		return model.Duration(time.Duration(r)), nil
	}
	return model.Value{Kind: kind, Lo: uint64(r)}, nil
}

func float(v model.Value) float64 {
	switch v.Kind {
	case model.KindFloat:
		return v.Float()
	case model.KindDecimal:
		return v.Decimal().Float64()
	}
	return float64(int64(v.Lo))
}

// text is string(x): a value as the language prints it.
func text(c *computer, x model.Value) string {
	switch x.Kind {
	case model.KindNone:
		return "none"
	case model.KindString:
		return c.text(x)
	case model.KindInt, model.KindBigint:
		return strconv.FormatInt(x.Int(), 10)
	case model.KindDecimal:
		return x.Decimal().String()
	case model.KindFloat:
		return strconv.FormatFloat(x.Float(), 'g', -1, 64)
	case model.KindBool:
		return strconv.FormatBool(x.Bool())
	case model.KindDate:
		return x.Date().Format(time.DateOnly)
	case model.KindTimestamp:
		return x.Timestamp().Format(time.RFC3339Nano)
	case model.KindEnum:
		return strconv.Itoa(x.Index())
	}
	return fmt.Sprint(x.Lo)
}

// order compares two values of a sort key: none after every value going
// up, before them going down (as the databases' defaults).
func order(a *model.Arena, x, y model.Value, desc bool) int {
	var r int
	switch {
	case x.Kind == model.KindNone && y.Kind == model.KindNone:
		return 0
	case x.Kind == model.KindNone:
		r = 1
	case y.Kind == model.KindNone:
		r = -1
	default:
		r = a.Compare(x, y)
	}
	if desc {
		return -r
	}
	return r
}

// keyString is a group's identity: its keys' kinds and bytes.
func keyString(a *model.Arena, keys []model.Value) string {
	var b []byte
	for _, k := range keys {
		b = append(b, byte(k.Kind))
		b = binary.AppendUvarint(b, uint64(k.Type))
		switch k.Kind {
		case model.KindString, model.KindBytes:
			d := a.Data(k)
			b = binary.AppendUvarint(b, uint64(len(d)))
			b = append(b, d...)
		case model.KindID:
			if k.Boxed() {
				b = append(b, keyString(a, a.Elems(k)[:1])...)
				continue
			}
			b = binary.AppendUvarint(b, k.Lo)
			b = binary.AppendUvarint(b, k.Hi)
		default:
			b = binary.AppendUvarint(b, k.Lo)
			b = binary.AppendUvarint(b, k.Hi)
		}
	}
	return string(b)
}

// ComputeRollup reads a rollup (A7): its groups computed over the rows —
// a distinct count's values kept — then outer over them, the groups' keys
// and measures its columns by name. A store keeps the groups as the rows
// come; the reference makes them anew each time.
func ComputeRollup(a *model.Arena, s *model.Schema, r *model.RollupSpec, outer *model.AggSpec, ra *model.Arena, rows func(yield func(*Row) bool)) (model.AggRows, error) {
	inner := *r.Spec
	inner.Stream, inner.Page, inner.Limit, inner.Totals = true, false, 0, false
	ga := model.NewArena()
	ga.SetStatic(a.Static())
	groups, err := compute(ga, s, &inner, ra, rows, true, nil)
	if err != nil {
		return model.AggRows{}, err
	}
	named := map[string]int{}
	for i, n := range r.Names {
		named[n] = i
	}
	var grs []Row
	for _, g := range ga.Elems(groups.Groups) {
		grs = append(grs, Row{Type: outer.Type, Args: ga.Elems(g)})
	}
	o := *outer
	o.Event = model.AllEvents
	return compute(a, s, &o, ga, func(yield func(*Row) bool) {
		for i := range grs {
			if !yield(&grs[i]) {
				return
			}
		}
	}, false, named)
}

// RollupGroups are a rollup's groups over rows: its keys, then its
// measures, a distinct count's values as a list (A7) — what a store adds
// to the groups it keeps.
func RollupGroups(a *model.Arena, s *model.Schema, r *model.RollupSpec, ra *model.Arena, rows func(yield func(*Row) bool)) (model.AggRows, error) {
	inner := *r.Spec
	inner.Stream, inner.Page, inner.Limit, inner.Totals = true, false, 0, false
	return compute(a, s, &inner, ra, rows, true, nil)
}
