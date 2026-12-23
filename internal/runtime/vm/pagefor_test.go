package vm

import (
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// TestForOverPage: for … in a page goes over its items, as .items does.
func TestForOverPage(t *testing.T) {
	f := load(t, "testdata/pagefor", "")
	a := f.env.a
	f.put("Box", f.id("Box", 1), map[string]model.Value{"name": a.String("a")})
	f.put("Box", f.id("Box", 2), map[string]model.Value{"name": a.String("b")})
	out, err := f.query("Box", "Counted", role("admin"))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.show(out); !strings.Contains(got, "names: 2") {
		t.Fatalf("the count: %s", got)
	}
}
