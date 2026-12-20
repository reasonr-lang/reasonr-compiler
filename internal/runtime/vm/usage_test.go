package vm

import (
	"slices"
	"testing"

	"github.com/tycheg/reasonr-compiler/internal/model"
)

// TestUsage: the units that ran are the bits a Take gives, once: a
// command, the event it emitted and the arm it took; the others are not
// (plan 0051, G6).
func TestUsage(t *testing.T) {
	f := load(t, "testdata/branches", "")
	u := f.m.EnableUsage()
	if f.m.EnableUsage() != u {
		t.Fatal("a second usage table")
	}
	if _, err := f.exec("Order", f.id("Order", 1), "Place", role("admin"), model.Int(10), model.Bool(false)); err != nil {
		t.Fatal(err)
	}
	ran := func(bits []byte) []string {
		var out []string
		for i, n := range u.Units() {
			if bits[i/8]&(1<<(i%8)) != 0 {
				out = append(out, n.Kind+" "+n.Name)
			}
		}
		return out
	}
	got := ran(u.Take())
	if !slices.Contains(got, "command Order.Place") {
		t.Errorf("the command did not run: %v", got)
	}
	arms := 0
	for _, g := range got {
		if len(g) > 4 && g[:4] == "arm " {
			arms++
		}
	}
	all := 0
	for _, n := range u.Units() {
		if n.Kind == "arm" {
			all++
		}
	}
	if arms == 0 || arms >= all {
		t.Errorf("%d of %d arms ran", arms, all)
	}
	if again := ran(u.Take()); len(again) != 0 {
		t.Errorf("taken twice: %v", again)
	}
}
