package vm

import (
	"context"
	"testing"
	"time"

	"github.com/tycheg/reasonr-compiler/internal/model"
	"github.com/tycheg/reasonr-compiler/internal/runtime/agg"
	"github.com/tycheg/reasonr-compiler/internal/runtime/dec"
)

// aggEnv is the memory env with analytics rows (plan 0047).
type aggEnv struct {
	*memEnv
	s    *model.Schema
	ra   *model.Arena
	rows []agg.Row
}

func (e *aggEnv) Aggregate(_ context.Context, a *model.Arena, s *model.AggSpec) (model.AggRows, error) {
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
	env := &aggEnv{memEnv: f.env, s: f.s, ra: model.NewArena()}
	ride := f.typ("Ride")
	ev := f.s.Type(ride).Method("completed").Ref
	add := func(at string, class string, amount string, late int64) {
		ts, _ := time.Parse(time.RFC3339, at)
		env.rows = append(env.rows, agg.Row{Event: ev, ID: f.id("Ride", byte(len(env.rows)+1)), At: ts, Position: int64(len(env.rows) + 1),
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
	got := q(from, to, z, pr(model.None))
	// By day, then by the fares going down: Berlin's day of 23:30Z on the 1st
	// is the 2nd, so the 2nd's economy has two rides, one late.
	want := `[[DayClassRow(day: 2026-10-01, classCode: economy, rides: 1, fares: 10, late: 0, avgFare: 10), DayClassRow(day: 2026-10-02, classCode: comfort, rides: 1, fares: 30, late: 0, avgFare: 30)], o:2]`
	if got != want {
		t.Errorf("page 1:\n got %s\nwant %s", got, want)
	}
	got = q(from, to, z, pr(env.a.String("o:2")))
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
