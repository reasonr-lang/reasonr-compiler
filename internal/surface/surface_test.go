package surface_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/golden"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/surface"
	"github.com/reasonr-lang/reasonr-compiler/internal/wanttest"
)

// TestCheck: a customer's extension that names the base's inside gets
// E1014 where the # want comments say; one that names only the surface
// builds (plan 0068).
func TestCheck(t *testing.T) {
	fset := source.NewFileSet()
	mod, err := pipeline.Open(fset, filepath.Join("testdata", "hire"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"acme", "beta"} {
		m, err := mod.Model(ext)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range m.Program.Files {
			wanttest.Check(t, fset, f.Src, m.Diagnostics)
		}
	}
}

// TestSurface: the base's surface as text and JSON, and JSON read back.
func TestSurface(t *testing.T) {
	m, err := pipeline.Load(source.NewFileSet(), filepath.Join("testdata", "hire"), "base")
	if err != nil {
		t.Fatal(err)
	}
	s := surface.Of(m.Program, m.Info)
	var text, js bytes.Buffer
	if err := surface.WriteText(&text, s); err != nil {
		t.Fatal(err)
	}
	if err := surface.WriteJSON(&js, s); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "hire.surface.txt"), text.Bytes())
	back, err := surface.Parse(js.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := surface.Compare(back, s); len(got) > 0 {
		t.Errorf("a surface differs from its JSON: %v", got)
	}
	for _, key := range []string{"Hiring.Application.Reject", "Hiring.Application.stage", "Hiring.ApplicationRow.candidate", "slot Hiring.ApplicationPage.approval"} {
		if !s.Has(key) {
			t.Errorf("no %s in the surface", key)
		}
	}
	for _, key := range []string{"Hiring.Application.candidate", "Hiring.Application.refuse", "Hiring.Application.byStage"} {
		if s.Has(key) {
			t.Errorf("%s is inside, not in the surface", key)
		}
	}
}

// TestCompare: removing or retyping an item, or a new required parameter,
// breaks the extensions; a new optional parameter does not.
func TestCompare(t *testing.T) {
	old := &surface.Surface{Version: surface.Version, Types: []surface.Type{{Name: "A", Kind: "aggregate", ID: "uuid",
		Methods: []surface.Method{
			{Name: "Go", Kind: "command", Params: []surface.Field{{Name: "x", Type: "int"}}},
			{Name: "Gone", Kind: "command"},
			{Name: "Card", Kind: "query", Result: "ACard"},
		}}}}
	cur := &surface.Surface{Version: surface.Version, Types: []surface.Type{{Name: "A", Kind: "aggregate", ID: "uuid",
		Methods: []surface.Method{
			{Name: "Go", Kind: "command", Params: []surface.Field{{Name: "x", Type: "int?"}, {Name: "y", Type: "string"}, {Name: "z", Type: "string?"}}},
			{Name: "Card", Kind: "query", Result: "BCard"},
		}}}}
	got := surface.Compare(old, cur)
	want := []string{"A.Card: its result was ACard and is BCard", "A.Go: new required parameter y string", "A.Gone: the command is gone"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i, c := range got {
		if c.Item+": "+c.What != want[i] {
			t.Errorf("got %q, want %q", c.Item+": "+c.What, want[i])
		}
	}
}
