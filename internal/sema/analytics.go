package sema

import (
	"sort"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Aggregate searches (plan 0047): [Type.event] and [Type.events] read the
// analytics rows of a type's events, a row per event; .where filters the
// rows, .group names the keys, .having filters the groups, .sort orders
// them by keys and aggregates, and .select builds a value of the keys and
// the aggregates. The expressions over a row are those the stores compute.

// AggSearch is a checked aggregate search.
type AggSearch struct {
	Decl *types.Decl
	// Event is the one event of [Type.event]; nil for [Type.events].
	Event *types.Method
	// Columns are the row's columns by name: the event's fields ([T.events]:
	// the fields of every event, optional) and the row's own id, event and
	// committedAt.
	Columns map[string]*AggColumn
	Keys    []*AggKey
	Aggs    []*AggCall
	// Totals: no .group, the search is one value — the totals.
	Totals bool
	// Rollup is the rollup a search reads ([RidesByDay]); nil for a type's
	// events.
	Rollup *Rollup
	// Stream: the query answers stream<Row> (A5); Row is the select's
	// value type and Shape, for each of its fields, the group's key
	// (its number) or aggregate (the keys' count plus its number), -1 —
	// the field's default.
	Stream bool
	Row    *types.Decl
	Shape  []int
}

// AggColumn is a column of an aggregate search's rows.
type AggColumn struct {
	Name string
	Type types.Type
	// Own: the row's own column (id, event, committedAt), not an event's field.
	Own bool
	// Measure is a rollup's measure's aggregate (count, sum…); "" for a key
	// or an event's field.
	Measure string
}

// AggKey is a group key: its name and expression over a row.
type AggKey struct {
	Name  string
	Expr  ast.Expr
	Type  types.Type
	Index int
}

// AggCall is an aggregate: count(), sum(x), avg(x), min(x), max(x),
// countDistinct(x), quantile(x, q), each with if: condition.
type AggCall struct {
	Call  *ast.CallExpr
	Fn    string
	Arg   ast.Expr // or nil (count)
	If    ast.Expr // or nil
	Q     ast.Expr // quantile's q
	Type  types.Type
	Index int
}

// aggPhase is what an aggregate search's expression reads.
type aggPhase uint8

const (
	aggRows   aggPhase = iota + 1 // a row: .where, the keys, an aggregate's argument
	aggGroups                     // a group: .having, .sort, .select
)

// aggState is the aggregate search being checked.
type aggState struct {
	s     *AggSearch
	phase aggPhase
}

// ownColumns are the row's own columns; an event field of such a name is
// E1707.
var ownColumns = []string{"id", "event", "committedAt", "committedBy"}

// aggSearch checks an aggregate search and returns its type: the select's
// value for the totals, a page or a list of them by group.
func (b *body) aggSearch(x *ast.SearchExpr) types.Type {
	if b.kind != ctxQuery {
		b.c.bag.Add(diag.E0303, rangeOf(x), ctxNames[b.kind], textSearchOnly)
	}
	s := b.aggSource(x)
	if s == nil {
		b.skipAgg(x)
		return invalid
	}
	b.c.info.TypeRefs[x] = s.Decl
	if b.c.info.AggSearches == nil {
		b.c.info.AggSearches = map[*ast.SearchExpr]*AggSearch{}
		b.c.info.AggCalls = map[*ast.CallExpr]*AggCall{}
	}
	b.c.info.AggSearches[x] = s
	saved := b.agg
	b.agg = &aggState{s: s, phase: aggRows}
	defer func() { b.agg = saved }()
	if x.Filter != nil {
		b.c.bag.Add(diag.E1705, rangeOf(x.Filter), diag.Message{Format: "an aggregate search filters its rows with .where"})
	}
	if x.Totals != nil {
		b.c.bag.Add(diag.E1705, rangeOf(x.Totals), diag.Message{Format: ".totals counts a search's records; an aggregate search counts with count()"})
	}
	if x.Where != nil {
		// The rows the groups and the aggregates read passed the filter:
		// its facts hold for them (at != none narrows at).
		whenTrue, _ := b.cond(x.Where)
		b.computable(x.Where)
		savedFacts := b.facts
		b.facts = savedFacts.with(whenTrue)
		defer func() { b.facts = savedFacts }()
	}
	if x.Group != nil {
		seen := map[string]bool{}
		for _, a := range x.Group.Args {
			if a.Name == nil {
				b.c.bag.Add(diag.E1705, rangeOf(a.Value), diag.Message{Format: "a group key is named: .group(day: committedAt.dateIn(z))"})
				b.expr(a.Value, nil)
				continue
			}
			t := b.expr(a.Value, nil)
			b.computable(a.Value)
			if seen[a.Name.Name] {
				b.c.bag.Add(diag.E1705, rangeOf(a.Name), diag.Message{Format: "the group key %s is named twice", Args: []any{a.Name.Name}})
			}
			seen[a.Name.Name] = true
			if !types.IsInvalid(t) && !groupable(t) {
				b.c.bag.Add(diag.E1702, rangeOf(a.Value), b.c.quote(a.Value), diag.Message{Format: "a group key is a scalar: a number, a string, a date or a time, an enumeration value or an identifier"})
			}
			s.Keys = append(s.Keys, &AggKey{Name: a.Name.Name, Expr: a.Value, Type: t, Index: len(s.Keys)})
		}
	}
	s.Totals = x.Group == nil
	b.agg.phase = aggGroups
	if x.Having != nil {
		b.check(x.Having, tBool)
	}
	for _, k := range x.Sort {
		b.aggSortKey(k)
	}
	if x.Page != nil {
		b.check(x.Page, &types.PageReq{})
	}
	if x.Limit != nil {
		b.check(x.Limit, tInt)
	}
	_, s.Stream = b.result.(*types.Stream)
	switch {
	case s.Totals && (x.Page != nil || x.Limit != nil || len(x.Sort) > 0 || x.Having != nil):
		b.c.bag.Add(diag.E1706, rangeOf(x), diag.Message{Format: "without .group an aggregate search is one value, the totals: .having, .sort, .page and .limit need .group"})
	case s.Stream && (s.Totals || x.Page != nil || x.Limit != nil):
		b.c.bag.Add(diag.E1706, rangeOf(x), diag.Message{Format: "a stream answers every group of a grouped report: .group without .page and .limit"})
	case !s.Totals && !s.Stream && x.Page == nil && x.Limit == nil:
		b.c.bag.Add(diag.E1706, rangeOf(x), diag.Message{Format: "a grouped report is read in pages: .page(pageReq), .limit(n) for a top of at most 100 groups, or as a stream: the query returns stream<Row>"})
	}
	if x.Select == nil {
		b.c.bag.Add(diag.E1706, rangeOf(x), diag.Message{Format: "an aggregate search builds its value with .select: .select(Row(day: day, rides: count()))"})
		return invalid
	}
	elem := b.expr(x.Select, nil)
	if types.IsInvalid(elem) {
		return invalid
	}
	if s.Stream {
		b.streamShape(s, x.Select)
		return &types.Stream{Elem: elem}
	}
	switch {
	case s.Totals:
		return elem
	case x.Page != nil:
		return &types.Page{Elem: elem}
	}
	return &types.List{Elem: elem}
}

// skipAgg checks the sections of a search whose source is not found, so
// that their names are resolved without false errors.
func (b *body) skipAgg(x *ast.SearchExpr) {
	if x.Page != nil {
		b.check(x.Page, &types.PageReq{})
	}
	if x.Limit != nil {
		b.check(x.Limit, tInt)
	}
}

// aggSource resolves [Type.event] or [Type.events] and the row's columns.
func (b *body) aggSource(x *ast.SearchExpr) *AggSearch {
	if x.Event == nil {
		if r := b.c.rollup(x.Type.Name); r != nil {
			return b.rollupSource(x, r)
		}
	}
	d := b.c.lookup(x.Type, x.Type.Name)
	if d == nil {
		b.c.unknownType(x.Type, x.Type.Name)
		return nil
	}
	if !b.c.visible(d, x) {
		b.c.closed(x.Type, d.Name, d.Context)
		return nil
	}
	if x.Event == nil {
		b.c.bag.Add(diag.E1701, rangeOf(x.Type), d.Name, diag.Message{Format: "an aggregate search reads a type's events: [%s.<event>] or [%s.events]", Args: []any{d.Name, d.Name}})
		return nil
	}
	if d.Kind != types.EntityDecl && d.Kind != types.ActorDecl {
		b.c.bag.Add(diag.E1701, rangeOf(x.Type), d.Name, diag.Message{Format: "%s is a %s: only entities and actors raise events", Args: []any{d.Name, d.Kind}})
		return nil
	}
	s := &AggSearch{Decl: d, Columns: map[string]*AggColumn{}}
	var events []*types.Method
	if x.Event.Name == "events" {
		for _, m := range d.Methods {
			if m.Kind == types.Event {
				events = append(events, m)
			}
		}
		if len(events) == 0 {
			b.c.bag.Add(diag.E1701, rangeOf(x.Event), d.Name, diag.Message{Format: "%s has no events", Args: []any{d.Name}})
			return nil
		}
	} else {
		m := d.Method(x.Event.Name)
		if m == nil || m.Kind != types.Event {
			b.c.bag.Add(diag.E1701, rangeOf(x.Event), d.Name, diag.Message{Format: "%s has no event %s", Args: []any{d.Name, x.Event.Name}})
			return nil
		}
		s.Event, events = m, []*types.Method{m}
	}
	for _, m := range events {
		for _, p := range m.Params {
			if isOwnColumn(p.Name) {
				b.c.bag.Add(diag.E1707, rangeOf(x.Event), d.Name+"."+m.Name, p.Name)
				return nil
			}
			t := p.Type
			if s.Event == nil {
				t = optional(t) // a field another event does not have is none
			}
			if c := s.Columns[p.Name]; c != nil {
				if !identical(types.Unwrap(c.Type), types.Unwrap(t)) {
					// Two events give the name different types: the column cannot
					// be read, and reading it says so.
					c.Type = invalid
				}
				continue
			}
			s.Columns[p.Name] = &AggColumn{Name: p.Name, Type: t}
			if p.Personal {
				s.Columns[p.Name].Type = nil // read: E1704
			}
		}
	}
	s.Columns["id"] = &AggColumn{Name: "id", Type: d.ID, Own: true}
	s.Columns["event"] = &AggColumn{Name: "event", Type: tString, Own: true}
	s.Columns["committedAt"] = &AggColumn{Name: "committedAt", Type: tTimestamp, Own: true}
	// Who made the unit of work: none for a row the store has no author of
	// (rows made before 0.8.1).
	s.Columns["committedBy"] = &AggColumn{Name: "committedBy", Type: optional(tString), Own: true}
	return s
}

func isOwnColumn(name string) bool {
	for _, n := range ownColumns {
		if n == name {
			return true
		}
	}
	return false
}

// aggLookup resolves a name in an aggregate search: a row's column in the
// rows' expressions, a group key in the groups'.
func (b *body) aggLookup(id *ast.Ident) *Object {
	s := b.agg.s
	if b.agg.phase == aggGroups {
		for _, k := range s.Keys {
			if k.Name == id.Name {
				return &Object{Kind: ObjAggKey, Name: k.Name, Type: k.Type}
			}
		}
	}
	c := s.Columns[id.Name]
	if c == nil {
		return nil
	}
	switch {
	case c.Type == nil:
		b.c.bag.Add(diag.E1704, rangeOf(id), id.Name)
		return &Object{Kind: ObjAggColumn, Name: c.Name, Type: invalid}
	case b.agg.phase == aggGroups:
		b.c.bag.Add(diag.E1703, rangeOf(id), id.Name)
		return &Object{Kind: ObjAggColumn, Name: c.Name, Type: invalid}
	}
	if types.IsInvalid(c.Type) {
		b.c.bag.Add(diag.E1705, rangeOf(id), diag.Message{Format: "the events of %s give %s different types: read it from one event, [%s.<event>]", Args: []any{s.Decl.Name, id.Name, s.Decl.Name}})
	}
	return &Object{Kind: ObjAggColumn, Name: c.Name, Type: c.Type}
}

// aggNames are the names an aggregate search's expressions read: for "did
// you mean".
func (b *body) aggNames() []string {
	var out []string
	for name := range b.agg.s.Columns {
		out = append(out, name)
	}
	for _, k := range b.agg.s.Keys {
		out = append(out, k.Name)
	}
	sort.Strings(out)
	return out
}

// aggregate checks an aggregate call in a group's expression.
func (b *body) aggregate(x *ast.CallExpr, fun *ast.Ident) types.Type {
	if b.agg.phase != aggGroups {
		b.c.bag.Add(diag.E1705, rangeOf(x), diag.Message{Format: "%s() sums the rows of a group: it stands in .having, .sort and .select, not over a row", Args: []any{fun.Name}})
		b.skipArgs(x.Args)
		return invalid
	}
	a := &AggCall{Call: x, Fn: fun.Name, Index: len(b.agg.s.Aggs)}
	var pos []ast.Expr
	for _, arg := range x.Args.Args {
		switch {
		case arg.Name == nil:
			pos = append(pos, arg.Value)
		case arg.Name.Name == "if" && a.If == nil:
			a.If = arg.Value
		default:
			b.c.bag.Add(diag.E1705, rangeOf(arg.Name), diag.Message{Format: "an aggregate takes if: condition only"})
		}
	}
	want := 1
	switch a.Fn {
	case "count":
		want = 0
	case "quantile":
		want = 2
	}
	if len(pos) != want {
		b.c.bag.Add(diag.E1705, rangeOf(x), diag.Message{Format: "%s takes %s", Args: []any{fun.Name, aggArity[a.Fn]}})
		b.agg.phase = aggRows
		b.skipArgs(x.Args)
		b.agg.phase = aggGroups
		return invalid
	}
	b.agg.phase = aggRows
	var at types.Type
	if want > 0 {
		a.Arg = pos[0]
		at = b.expr(a.Arg, nil)
		b.computable(a.Arg)
		b.noAggregate(a.Arg)
	}
	if a.If != nil {
		b.check(a.If, tBool)
		b.computable(a.If)
		b.noAggregate(a.If)
	}
	b.agg.phase = aggGroups
	if a.Fn == "quantile" {
		a.Q = pos[1]
		b.check(a.Q, tFloat)
		if !b.isRowFree(a.Q) {
			b.c.bag.Add(diag.E1705, rangeOf(a.Q), diag.Message{Format: "the quantile's q is a value of the query, not of a row"})
		}
	}
	a.Type = invalid
	if !types.IsInvalid(at) || want == 0 {
		a.Type = b.aggType(x, a.Fn, at, a.If != nil)
	}
	b.agg.s.Aggs = append(b.agg.s.Aggs, a)
	b.c.info.AggCalls[x] = a
	if !types.IsInvalid(a.Type) {
		b.rollupAggregate(a)
	}
	if b.agg.s.Rollup != nil && (a.Fn == "sum" || a.Fn == "countDistinct") {
		a.Type = types.Unwrap(a.Type) // over a rollup's measure: never none
	}
	return a.Type
}

var aggArity = map[string]string{
	"count": "no argument: count(), count(if: cond)", "sum": "one argument", "avg": "one argument",
	"min": "one argument", "max": "one argument", "countDistinct": "one argument",
	"quantile": "two arguments: quantile(x, 0.95)",
}

// aggType is an aggregate's type by its argument's: count and countDistinct
// are int; sum is its argument's (none counts as 0); avg is a float, a
// decimal's a decimal; min, max and quantile are their argument's,
// optional when no row may come (a condition, an optional argument), and
// avg too.
func (b *body) aggType(x *ast.CallExpr, fn string, at types.Type, cond bool) types.Type {
	elem := types.Unwrap(at)
	maybe := cond || isOptional(at)
	switch fn {
	case "count", "countDistinct":
		if fn == "countDistinct" && !groupable(elem) {
			b.c.bag.Add(diag.E1705, rangeOf(x), diag.Message{Format: "countDistinct counts scalars: a number, a string, a date, an enumeration value or an identifier"})
			return invalid
		}
		return tInt
	case "sum":
		if !isNumeric(elem) && !isBasic(elem, types.Duration) {
			b.c.bag.Add(diag.E1705, rangeOf(x), diag.Message{Format: "sum adds numbers or durations, not %s", Args: []any{at}})
			return invalid
		}
		return elem
	case "avg", "quantile":
		if !isNumeric(elem) && !isBasic(elem, types.Duration) {
			b.c.bag.Add(diag.E1705, rangeOf(x), diag.Message{Format: "%s takes numbers or durations, not %s", Args: []any{fn, at}})
			return invalid
		}
		t := elem
		if fn == "avg" && !isBasic(elem, types.Decimal) && !isBasic(elem, types.Duration) {
			t = tFloat
		}
		if maybe {
			return optional(t)
		}
		return t
	case "min", "max":
		if !ordered(elem) {
			b.c.bag.Add(diag.E1705, rangeOf(x), diag.Message{Format: "%s takes values with an order, not %s", Args: []any{fn, at}})
			return invalid
		}
		if maybe {
			return optional(elem)
		}
		return elem
	}
	return invalid
}

// groupable reports whether a type can be a group key or counted distinct.
func groupable(t types.Type) bool {
	switch u := types.Unwrap(t).(type) {
	case *types.Basic:
		return u.Kind != types.Bytes
	case *types.Enum, *types.ID:
		return true
	}
	return false
}

// aggSortKey checks a sort key of an aggregate search: a group key's name
// or an aggregate.
func (b *body) aggSortKey(k *ast.SortKey) {
	if k.Path != nil {
		if len(k.Path.Elems) != 1 {
			b.c.bag.Add(diag.E1703, rangeOf(k.Path), k.Path.String())
			return
		}
		id := k.Path.Elems[0]
		for _, key := range b.agg.s.Keys {
			if key.Name == id.Name {
				return
			}
		}
		b.c.bag.Add(diag.E1703, rangeOf(id), id.Name)
		return
	}
	c, ok := k.Expr.(*ast.CallExpr)
	fun, _ := func() (*ast.Ident, bool) {
		if !ok {
			return nil, false
		}
		id, ok := c.Fun.(*ast.Ident)
		return id, ok
	}()
	if fun == nil || !isAggregateCall(c) {
		b.c.bag.Add(diag.E1703, rangeOf(k.Expr), b.c.quote(k.Expr))
		b.expr(k.Expr, nil)
		return
	}
	b.expr(k.Expr, nil)
}

// isAggregateCall reports whether x is a bare call of an aggregate (min and
// max with one argument).
func isAggregateCall(x *ast.CallExpr) bool {
	id, ok := x.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "count", "sum", "avg", "countDistinct", "quantile":
		return true
	case "min", "max":
		return len(x.Args.Args) == 1
	}
	return false
}

// noAggregate reports an aggregate inside an aggregate's argument.
func (b *body) noAggregate(x ast.Expr) {
	ast.Inspect(x, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && isAggregateCall(c) {
			if _, isAgg := b.c.info.AggCalls[c]; isAgg {
				b.c.bag.Add(diag.E1705, rangeOf(c), diag.Message{Format: "an aggregate does not stand in another's argument"})
				return false
			}
		}
		return true
	})
}

// isRowFree reports whether x reads no row column: a value the query
// computes before the store runs the search.
func (b *body) isRowFree(x ast.Expr) bool {
	free := true
	ast.Inspect(x, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if o := b.c.info.Uses[id]; o != nil && o.Kind == ObjAggColumn {
				free = false
			}
		}
		return free
	})
	return free
}

// columnPath is the column of a value object's field read over a row
// (price.amount); "" when x is not one.
func columnPath(info *Info, x ast.Expr) string {
	switch e := x.(type) {
	case *ast.Ident:
		if o := info.Uses[e]; o != nil && o.Kind == ObjAggColumn {
			return e.Name
		}
	case *ast.SelectorExpr:
		if e.Safe {
			return ""
		}
		if _, ok := types.Unwrap(info.Types[e.X]).(*types.Value); !ok {
			return ""
		}
		if base := columnPath(info, e.X); base != "" {
			return base + "." + e.Sel.Name
		}
	}
	return ""
}

// ColumnPath is the column a row's expression reads (price.amount), "" for
// another expression.
func ColumnPath(info *Info, x ast.Expr) string { return columnPath(info, x) }

// computable checks that an expression over a row is one the stores
// compute (§3 of plan 0047): columns, values of the query, constants,
// arithmetic, comparisons, &&, ||, !, ??, in, enumeration values, the time
// buckets, string(x). A part that reads no column is computed by the query
// first, whatever it is.
func (b *body) computable(x ast.Expr) {
	if x == nil || b.isRowFree(x) {
		return
	}
	switch e := x.(type) {
	case *ast.Ident:
		return
	case *ast.ParenExpr:
		b.computable(e.X)
		return
	case *ast.UnaryExpr:
		if e.Op == token.NOT || e.Op == token.SUB {
			b.computable(e.X)
			return
		}
	case *ast.BinaryExpr:
		switch e.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.EQ, token.NE, token.LT, token.LE, token.GT, token.GE,
			token.AND, token.OR, token.COALESCE:
			b.computable(e.X)
			b.computable(e.Y)
			return
		}
	case *ast.InExpr:
		b.computable(e.X)
		b.computable(e.Y)
		return
	case *ast.IsNoneExpr:
		b.computable(e.X)
		return
	case *ast.SelectorExpr:
		// A value object's field: price.amount, a column of its own.
		if columnPath(b.c.info, e) != "" {
			return
		}
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "dateIn", "hourIn", "weekIn", "monthIn":
				b.computable(sel.X)
				for _, a := range e.Args.Args {
					if !b.isRowFree(a.Value) {
						b.c.bag.Add(diag.E1702, rangeOf(a.Value), b.c.quote(a.Value), diag.Message{Format: "a time bucket's zone is a value of the query, not of a row"})
					}
				}
				return
			}
		}
		if id, ok := e.Fun.(*ast.Ident); ok && id.Name == "string" && len(e.Args.Args) == 1 {
			b.computable(e.Args.Args[0].Value)
			return
		}
	}
	b.c.bag.Add(diag.E1702, rangeOf(x), b.c.quote(x), diag.Message{Format: "over a row the stores compute columns, values of the query, arithmetic, comparisons, &&, ||, !, ??, in, the time buckets (dateIn, hourIn, weekIn, monthIn) and string(x)"})
}

// streamShape checks a stream's select: a value object built of the
// group's keys and aggregates alone, as the engine builds each item while
// it reads the groups (no query runs per item).
func (b *body) streamShape(s *AggSearch, x ast.Expr) {
	bad := func(n ast.Node) {
		b.c.bag.Add(diag.E1706, rangeOf(n), diag.Message{Format: "a stream's item is a value built of the group's keys and aggregates: Row(day: day, rides: count())"})
	}
	call, ok := x.(*ast.CallExpr)
	c := b.c.info.Calls[call]
	if !ok || c == nil || c.Kind != CallConstruct || c.Decl.Kind != types.ValueDecl {
		bad(x)
		return
	}
	s.Row = c.Decl
	s.Shape = make([]int, len(c.Decl.Fields))
	for i := range s.Shape {
		s.Shape[i] = -1
	}
	for _, a := range call.Args.Args {
		if a.Name == nil {
			bad(a.Value)
			continue
		}
		fi := -1
		for i, f := range c.Decl.Fields {
			if f.Name == a.Name.Name {
				fi = i
			}
		}
		if fi < 0 {
			continue
		}
		switch v := a.Value.(type) {
		case *ast.Ident:
			if o := b.c.info.Uses[v]; o != nil && o.Kind == ObjAggKey {
				for _, k := range s.Keys {
					if k.Name == v.Name {
						s.Shape[fi] = k.Index
					}
				}
				continue
			}
		case *ast.CallExpr:
			if ag := b.c.info.AggCalls[v]; ag != nil {
				s.Shape[fi] = len(s.Keys) + ag.Index
				continue
			}
		}
		bad(a.Value)
	}
}
