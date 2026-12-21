package vm

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/agg"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/dec"
)

// aggEnv is the memory env with analytics rows (plan 0047).
type aggEnv struct {
	*memEnv
	m    *Machine
	s    *model.Schema
	ra   *model.Arena
	rows []agg.Row
}

func (e *aggEnv) Aggregate(ctx context.Context, a *model.Arena, s *model.AggSpec) (model.AggRows, error) {
	rows := func(yield func(*agg.Row) bool) {
		for i := range e.rows {
			if !yield(&e.rows[i]) {
				return
			}
		}
	}
	if s.Rollup != "" {
		rs, err := e.m.Rollups(ctx, model.NewArena())
		if err != nil {
			return model.AggRows{}, err
		}
		for i := range rs {
			if rs[i].Name == s.Rollup {
				return agg.ComputeRollup(a, e.s, &rs[i], s, e.ra, rows)
			}
		}
		return model.AggRows{}, fmt.Errorf("no rollup %s", s.Rollup)
	}
	return agg.Compute(a, e.s, s, e.ra, func(yield func(*agg.Row) bool) {
		for i := range e.rows {
			if !yield(&e.rows[i]) {
				return
			}
		}
	})
}

// TestAggregate: completed rides grouped by day and class in a zone, with
// a conditional count, an average, a sort by a sum and pages; the totals
// over all rows.
func TestAggregate(t *testing.T) {
	f := load(t, "testdata/analytics", "")
	env := &aggEnv{memEnv: f.env, m: f.m, s: f.s, ra: model.NewArena()}
	ride := f.typ("Ride")
	ev := f.s.Type(ride).Method("completed").Ref
	add := func(at string, class string, amount string, late int64) {
		ts, _ := time.Parse(time.RFC3339, at)
		env.rows = append(env.rows, agg.Row{Type: ride, Event: ev, ID: f.id("Ride", byte(len(env.rows)+1)), At: ts, Position: int64(len(env.rows) + 1),
			Args: []model.Value{f.enum("Class", class), model.Decimal(dec.MustParse(amount)), model.Int(late)}})
	}
	// Berlin: 23:30Z on the 1st is the 2nd there.
	add("2026-10-01T10:00:00Z", "economy", "10.00", 0)
	add("2026-10-01T23:30:00Z", "economy", "20.00", 7)
	add("2026-10-02T08:00:00Z", "economy", "5.50", 6)
	add("2026-10-02T09:00:00Z", "comfort", "30.00", 0)
	add("2026-10-03T09:00:00Z", "comfort", "1.00", 0) // after the range
	from, to := model.Date(2026, 10, 1), model.Date(2026, 10, 2)
	z := env.a.String("Europe/Berlin")
	f.env = env.memEnv
	pr := func(cursor model.Value) model.Value {
		return env.a.End(model.KindPageRequest, 0, func() int { m := env.a.Mark(); env.a.Push(model.Int(2)); env.a.Push(cursor); return m }())
	}
	q := func(args ...model.Value) string {
		ti, mi := f.s.Method("Ride", "ByDay")
		out, err := f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref, Args: env.a.Record(0, args...), Arena: env.a,
			Caller: f.caller(role("admin")), Now: f.now}, env)
		if err != nil {
			t.Fatal(err)
		}
		return f.show(out)
	}
	got := q(from, to, pr(model.None), z)
	// By day, then by the fares going down: Berlin's day of 23:30Z on the 1st
	// is the 2nd, so the 2nd's economy has two rides, one late.
	want := `[[DayClassRow(day: 2026-10-01, classCode: economy, rides: 1, fares: 10, late: 0, avgFare: 10), DayClassRow(day: 2026-10-02, classCode: comfort, rides: 1, fares: 30, late: 0, avgFare: 30)], o:2]`
	if got != want {
		t.Errorf("page 1:\n got %s\nwant %s", got, want)
	}
	got = q(from, to, pr(env.a.String("o:2")), z)
	want = `[[DayClassRow(day: 2026-10-02, classCode: economy, rides: 2, fares: 25.5, late: 2, avgFare: 12.75)], none]`
	if got != want {
		t.Errorf("page 2:\n got %s\nwant %s", got, want)
	}
	ti, mi := f.s.Method("Ride", "All")
	out, err := f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref, Args: env.a.Record(0), Arena: env.a,
		Caller: f.caller(role("admin")), Now: f.now}, env)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.show(out), `Totals(rides: 5, fares: 66.5)`; got != want {
		t.Errorf("totals: got %s, want %s", got, want)
	}
}

// TestCallerZone: a parameter whose default is callerZone takes the zone
// of the caller's app, UTC without one.
func TestCallerZone(t *testing.T) {
	f := load(t, "testdata/analytics", "")
	env := &aggEnv{memEnv: f.env, m: f.m, s: f.s, ra: model.NewArena()}
	ride := f.typ("Ride")
	ev := f.s.Type(ride).Method("completed").Ref
	ts, _ := time.Parse(time.RFC3339, "2026-10-01T23:30:00Z")
	env.rows = append(env.rows, agg.Row{Type: ride, Event: ev, ID: f.id("Ride", 1), At: ts, Position: 1,
		Args: []model.Value{f.enum("Class", "economy"), model.Decimal(dec.MustParse("1.00")), model.Int(0)}})
	ti, mi := f.s.Method("Ride", "ByDay")
	day := func(zone string) string {
		c := f.caller(role("admin"))
		c.Zone = zone
		pr := env.a.End(model.KindPageRequest, 0, func() int { m := env.a.Mark(); env.a.Push(model.Int(5)); env.a.Push(model.None); return m }())
		out, err := f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref,
			Args: env.a.Record(0, model.Date(2026, 9, 30), model.Date(2026, 10, 3), pr), Arena: env.a, Caller: c, Now: f.now}, env)
		if err != nil {
			t.Fatal(err)
		}
		return f.show(out)
	}
	if got := day(""); !strings.Contains(got, "day: 2026-10-01") {
		t.Errorf("UTC: %s", got)
	}
	if got := day("Europe/Berlin"); !strings.Contains(got, "day: 2026-10-02") {
		t.Errorf("Berlin: %s", got)
	}
}

// TestAggregateValueField: a value object's field is a column of its own.
func TestAggregateValueField(t *testing.T) {
	f := load(t, "testdata/analytics", "")
	env := &aggEnv{memEnv: f.env, m: f.m, s: f.s, ra: model.NewArena()}
	pay := f.typ("Payment")
	ev := f.s.Type(pay).Method("paid").Ref
	ride := pay
	money := func(amount, currency string) model.Value {
		return env.ra.Record(f.typ("Money"), model.Decimal(dec.MustParse(amount)), env.ra.String(currency)).Value()
	}
	for i, m := range []model.Value{money("10.00", "EUR"), money("5.00", "USD"), money("2.50", "EUR")} {
		env.rows = append(env.rows, agg.Row{Type: ride, Event: ev, ID: f.id("Payment", byte(i+1)), At: f.now, Position: int64(i + 1), Args: []model.Value{m}})
	}
	ti, mi := f.s.Method("Payment", "InEuro")
	out, err := f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref, Args: env.a.Record(0), Arena: env.a,
		Caller: f.caller(role("admin")), Now: f.now}, env)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.show(out), `Paid(payments: 2, total: 12.5)`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestAggregateStream: a stream's items go to the call's sink, one per
// group; without a sink they are the result.
func TestAggregateStream(t *testing.T) {
	f := load(t, "testdata/analytics", "")
	env := &aggEnv{memEnv: f.env, m: f.m, s: f.s, ra: model.NewArena()}
	ride := f.typ("Ride")
	ev := f.s.Type(ride).Method("completed").Ref
	for i := range 150 {
		env.rows = append(env.rows, agg.Row{Type: ride, Event: ev, ID: f.id("Ride", byte(i)), At: f.now.AddDate(0, 0, -i), Position: int64(i + 1),
			Args: []model.Value{f.enum("Class", "economy"), model.Decimal(dec.MustParse("2.00")), model.Int(0)}})
	}
	ti, mi := f.s.Method("Ride", "Export")
	var n int
	out, err := f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref, Args: env.a.Record(0), Arena: env.a,
		Caller: f.caller(role("admin")), Now: f.now, Stream: func(a *model.Arena, item model.Value) error {
			n++
			if got := a.Elems(item)[2].Int(); got != 1 {
				t.Errorf("rides %d", got)
			}
			return nil
		}}, env)
	if err != nil || len(out.Errors) > 0 {
		t.Fatal(err, out)
	}
	if n != 150 {
		t.Errorf("%d items, want 150 — more than a page's 100", n)
	}
	out, err = f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref, Args: env.a.Record(0), Arena: env.a,
		Caller: f.caller(role("admin")), Now: f.now}, env)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Arena.Len(out.Result); got != 150 {
		t.Errorf("collected %d items", got)
	}
}

// TestRollup: a rollup's template comes from the program, and a read of it
// re-groups its groups — counts and sums added, maximums the greatest.
func TestRollup(t *testing.T) {
	f := load(t, "testdata/analytics", "")
	env := &aggEnv{memEnv: f.env, m: f.m, s: f.s, ra: model.NewArena()}
	rs, err := f.m.Rollups(context.Background(), model.NewArena())
	if err != nil || len(rs) != 1 || rs[0].Name != "RidesByDay" || len(rs[0].Spec.Keys) != 2 || len(rs[0].Spec.Aggs) != 3 {
		t.Fatalf("rollups %+v %v", rs, err)
	}
	if got := strings.Join(rs[0].Names, ","); got != "day,classCode,rides,fares,late" {
		t.Errorf("names %s", got)
	}
	ride := f.typ("Ride")
	ev := f.s.Type(ride).Method("completed").Ref
	add := func(at, class, amount string, late int64) {
		ts, _ := time.Parse(time.RFC3339, at)
		env.rows = append(env.rows, agg.Row{Type: ride, Event: ev, ID: f.id("Ride", byte(len(env.rows)+1)), At: ts, Position: int64(len(env.rows) + 1),
			Args: []model.Value{f.enum("Class", class), model.Decimal(dec.MustParse(amount)), model.Int(late)}})
	}
	add("2026-10-01T10:00:00Z", "economy", "10.00", 0)
	add("2026-10-02T10:00:00Z", "economy", "20.00", 9)
	add("2026-10-02T11:00:00Z", "comfort", "30.00", 3)
	ti, mi := f.s.Method("Dashboard", "ByClass")
	pr := env.a.End(model.KindPageRequest, 0, func() int { m := env.a.Mark(); env.a.Push(model.Int(10)); env.a.Push(model.None); return m }())
	out, err := f.m.Query(context.Background(), model.QueryCall{Type: ti.Ref, Query: mi.Ref, Args: env.a.Record(0, pr), Arena: env.a,
		Caller: f.caller(role("admin")), Now: f.now}, env)
	if err != nil || len(out.Errors) > 0 {
		t.Fatal(err, out)
	}
	if got, want := f.show(out), `[[ClassRow(classCode: economy, rides: 2, fares: 30, late: 9), ClassRow(classCode: comfort, rides: 1, fares: 30, late: 3)], none]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
