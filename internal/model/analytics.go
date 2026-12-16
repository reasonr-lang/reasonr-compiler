package model

import "context"

// Analytics (plan 0047): an aggregate search reads the analytics rows of a
// type's events — a row per event, its columns the event's fields and the
// row's own id, event and committedAt — and the store groups and
// aggregates them. The expressions are trees the stores translate: memory
// evaluates them, a database turns them into its SQL.

// AggOp is an aggregate search's expression node.
type AggOp uint8

const (
	AggColumn   AggOp = iota // a row's column (Column)
	AggValue                 // a value the query computed (Value)
	AggKey                   // a group key (Index), in .having
	AggAgg                   // an aggregate (Index), in .having
	AggAdd                   // Args[0] + Args[1]
	AggSub                   // -
	AggMul                   // *
	AggDiv                   // /
	AggEq                    // ==
	AggNe                    // !=
	AggLt                    // <
	AggLe                    // <=
	AggGt                    // >
	AggGe                    // >=
	AggAnd                   // &&
	AggOr                    // ||
	AggNot                   // !Args[0]
	AggNeg                   // -Args[0]
	AggCoalesce              // Args[0] ?? Args[1]
	AggIn                    // Args[0] in Args[1] (a list or a set value)
	AggIsNone                // Args[0] is none
	AggDateIn                // the date of timestamp Args[0] in zone Args[1]
	AggHourIn                // the hour (0–23) of timestamp Args[0] in zone Args[1]
	AggWeekIn                // the ISO week's Monday of timestamp Args[0] in zone Args[1]
	AggMonthIn               // the month's first day of timestamp Args[0] in zone Args[1]
	AggString                // string(Args[0])
	aggOpCount
)

var aggOpNames = [...]string{
	AggColumn: "column", AggValue: "value", AggKey: "key", AggAgg: "agg", AggAdd: "+", AggSub: "-", AggMul: "*", AggDiv: "/",
	AggEq: "==", AggNe: "!=", AggLt: "<", AggLe: "<=", AggGt: ">", AggGe: ">=", AggAnd: "&&", AggOr: "||", AggNot: "!",
	AggNeg: "neg", AggCoalesce: "??", AggIn: "in", AggIsNone: "isNone", AggDateIn: "dateIn", AggHourIn: "hourIn",
	AggWeekIn: "weekIn", AggMonthIn: "monthIn", AggString: "string",
}

func (o AggOp) String() string {
	if o < aggOpCount {
		return aggOpNames[o]
	}
	return "?"
}

// Valid reports whether the operation is known.
func (o AggOp) Valid() bool { return o < aggOpCount }

// AggExpr is an expression over a row or a group.
type AggExpr struct {
	Op     AggOp
	Column string // AggColumn: an event's field, or id, event, committedAt
	Value  Value  // AggValue
	Index  int    // AggKey, AggAgg
	Args   []*AggExpr
}

// AggFunc is an aggregate.
type AggFunc uint8

const (
	AggCount AggFunc = iota
	AggSum
	AggAvg
	AggMin
	AggMax
	AggCountDistinct
	AggQuantile
	aggFuncCount
)

var aggFuncNames = [...]string{AggCount: "count", AggSum: "sum", AggAvg: "avg", AggMin: "min", AggMax: "max",
	AggCountDistinct: "countDistinct", AggQuantile: "quantile"}

func (f AggFunc) String() string {
	if f < aggFuncCount {
		return aggFuncNames[f]
	}
	return "?"
}

// Valid reports whether the aggregate is known.
func (f AggFunc) Valid() bool { return f < aggFuncCount }

// AggFuncByName returns the aggregate of a name.
func AggFuncByName(name string) (AggFunc, bool) {
	for i, n := range aggFuncNames {
		if n == name {
			return AggFunc(i), true
		}
	}
	return 0, false
}

// AggFn is an aggregate of a search: its argument (nil for count), its
// condition (nil: every row), and quantile's q.
type AggFn struct {
	Func AggFunc
	Arg  *AggExpr
	If   *AggExpr
	Q    float64
	// Kind is the kind of the argument's values (none for count): a store
	// sums ints as ints, decimals exactly.
	Kind Kind
	// Result is the aggregate's type: a store gives its values back by it.
	Result Type
}

// AggSortKey orders the groups: by a key (Agg false) or by an aggregate.
type AggSortKey struct {
	Agg   bool
	Index int
	Desc  bool
}

// AllEvents is AggSpec.Event of [Type.events].
const AllEvents = ^MethodRef(0)

// AggSpec is an aggregate search: the source, the rows' condition, the
// keys, the aggregates, the groups' condition, the order and the page.
type AggSpec struct {
	Type  TypeRef
	Event MethodRef // AllEvents: every event of the type
	Where *AggExpr  // nil: every row
	Keys  []*AggExpr
	// KeyTypes are the keys' types: a store gives the groups back by them.
	KeyTypes []Type
	Aggs     []AggFn
	Having   *AggExpr // nil: every group
	Sort     []AggSortKey
	// Totals: no keys, one group of every row — the search's single value
	// (a group even when no row matches).
	Totals bool
	Page   bool
	Size   int
	Cursor Value // a page's cursor: string or None
	Limit  int   // without Page; 0 with Totals
	// Stream: every group, read in chunks (stream<T>); no limit of 100.
	Stream bool
	// Rollup is the rollup the search reads by name (A7): its columns are
	// the rollup's keys and measures; "" — the type's events.
	Rollup string
	// Scope is the caller's scopes on the type (plan 0029): only the rows of
	// entities whose current fields pass them count; nil — no restriction.
	// The engine sets it, not the program.
	Scope *AggScope
}

// AggScope is the caller's scopes on a search's type: Conds joined with &&,
// then one of Any's groups (the granted scopes the caller holds, ||); Deny —
// no row. The values are in the search's arena.
type AggScope struct {
	Deny  bool
	Conds []Cond
	Any   [][]Cond
}

// AggRows are an aggregate search's groups: each a record of its keys,
// then its aggregates, in the spec's order.
type AggRows struct {
	Groups Value // a list of records
	Next   Value // the next page's cursor: string; None at the end
}

// AnalyticsEnv is an Env that runs aggregate searches (plan 0047). An Env
// without it fails such a query with "not available here".
type AnalyticsEnv interface {
	Aggregate(ctx context.Context, a *Arena, s *AggSpec) (AggRows, error)
}

// StreamEnv is an AnalyticsEnv that reads a stream's groups in chunks:
// fn gets each group in an arena of the chunk, valid until it returns, so
// memory stays the same however many groups there are.
type StreamEnv interface {
	AggregateStream(ctx context.Context, a *Arena, s *AggSpec, fn func(ga *Arena, group Value) error) error
}

// RollupSpec is a rollup of a program (A7): its keys and its measures'
// aggregates over the source's rows, the engine keeping their groups as
// the rows come; Names are the keys' then the measures' names.
type RollupSpec struct {
	Name  string
	Spec  *AggSpec
	Names []string
}

// Rolluper is an interpreter whose program has rollups: Rollups builds
// their templates in arena a.
type Rolluper interface {
	Rollups(ctx context.Context, a *Arena) ([]RollupSpec, error)
}
