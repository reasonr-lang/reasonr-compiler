package uigen_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/golden"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/rfcblocks"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// TestTaxi: the taxi UI program matches the golden file.
func TestTaxi(t *testing.T) {
	for _, ext := range []string{"", "acme"} {
		m, err := pipeline.Load(source.NewFileSet(), filepath.Join(rfcblocks.Examples(), "taxi"), ext)
		if err != nil {
			t.Fatal(err)
		}
		if m.HasErrors() {
			t.Fatal(m.Diagnostics)
		}
		data, err := json.MarshalIndent(uigen.Generate(m.Info), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		name := "taxi.ui.json"
		if ext != "" {
			name = "taxi." + ext + ".ui.json"
		}
		golden.Check(t, filepath.Join("testdata", name), append(data, '\n'))
		if ext == "" {
			for name, text := range uigen.TypeScript(uigen.Generate(m.Info)) {
				golden.Check(t, filepath.Join("testdata", "taxi.ui", name), []byte(text))
			}
		}
	}
}

// TestContexts: a file per bounded context, its types and primitives under
// short names, two contexts with a Card and a Badge each.
func TestContexts(t *testing.T) {
	m, err := pipeline.Load(source.NewFileSet(), filepath.Join("testdata", "contexts"), "")
	if err != nil {
		t.Fatal(err)
	}
	if m.HasErrors() {
		t.Fatal(m.Diagnostics)
	}
	files := uigen.TypeScript(uigen.Generate(m.Info))
	for name, text := range files {
		golden.Check(t, filepath.Join("testdata", "contexts.ui", name), []byte(text))
	}
	if len(files) != 3 {
		t.Errorf("%d files, expected index.ts, Sales.ts, Billing.ts", len(files))
	}
}

// TestSections: screens across contexts (compiler plan 0066): a shared
// section two contexts' screens join, a context's section another context
// adds a tab to through its ACL, an imported screen embedded and opened.
func TestSections(t *testing.T) {
	m, err := pipeline.Load(source.NewFileSet(), filepath.Join("testdata", "sections"), "")
	if err != nil {
		t.Fatal(err)
	}
	if m.HasErrors() {
		t.Fatal(m.Diagnostics)
	}
	data, err := json.MarshalIndent(uigen.Generate(m.Info), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "sections.ui.json"), append(data, '\n'))
	// The app's graph (plan 0067): the menu, the rows opened, the section's
	// tabs between its members, the embedded screen.
	graph, err := json.MarshalIndent(uigen.Generate(m.Info).Graph("Console"), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "sections.graph.json"), append(graph, '\n'))
}
