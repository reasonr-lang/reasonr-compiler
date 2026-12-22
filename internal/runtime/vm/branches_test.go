package vm

import (
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// TestBranches: the arms the commands took are marked; the others are
// listed by line (plan 0049, T5).
func TestBranches(t *testing.T) {
	f := load(t, "testdata/branches", "")
	cov := f.m.CoverBranches()
	if cov.Total() == 0 {
		t.Fatal("no branches counted")
	}
	if all, none := cov.TotalOf(func(string) bool { return true }), cov.TotalOf(func(string) bool { return false }); all != cov.Total() || none != 0 {
		t.Fatalf("TotalOf: %d of %d, %d", all, cov.Total(), none)
	}
	admin := role("admin")
	if _, err := f.exec("Order", f.id("Order", 1), "Place", admin, model.Int(10), model.Bool(false)); err != nil {
		t.Fatal(err)
	}
	untaken := func() map[int][]int {
		got := map[int][]int{} // a line's untaken arms: the lines they go on to
		for _, a := range cov.Untaken() {
			if !strings.HasSuffix(a.File, "m.rr") || a.Func != "Order.Place" && !strings.HasPrefix(a.Func, "Order.") {
				t.Errorf("an arm outside the model's: %+v", a)
			}
			got[a.Line] = append(got[a.Line], a.To)
		}
		return got
	}
	got := untaken()
	if w := got[9]; len(w) != 1 || w[0] != 10 {
		t.Errorf("line 9 (if amount <= 0): untaken %v, want the way to line 10 (badAmount)", w)
	}
	if len(got[12]) == 0 {
		t.Errorf("line 12 (if fast && amount > 100): every arm taken: %v", got)
	}
	// A rush order and a bad amount take the rest.
	if _, err := f.exec("Order", f.id("Order", 2), "Place", admin, model.Int(500), model.Bool(true)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec("Order", f.id("Order", 3), "Place", admin, model.Int(-1), model.Bool(false)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec("Order", f.id("Order", 4), "Place", admin, model.Int(50), model.Bool(true)); err != nil {
		t.Fatal(err)
	}
	if got := untaken(); len(got) != 0 {
		t.Errorf("arms left after every path: %v", got)
	}
	if f.m.CoverBranches() != cov {
		t.Error("a second call counts again")
	}
}
