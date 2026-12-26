package reasonr

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
)

// TestPackage: a customer's extension built against the base's package,
// without the base's sources, links the program the sources give (compiler
// plan 0068): every function of the program built together is the linked
// program's, the same; the package holds no line of a body.
func TestPackage(t *testing.T) {
	src := filepath.Join("testdata", "hire")
	var pkg bytes.Buffer
	b, err := encodePackage(src, &pkg)
	if err != nil || b.HasErrors {
		t.Fatalf("package: %v %s", err, b.Diagnostics)
	}
	for _, body := range []string{"refuse(why: why)", "candidate = name", "return ApplicationCard("} {
		if bytes.Contains(pkg.Bytes(), []byte(body)) {
			t.Errorf("the package holds a body's line %q", body)
		}
	}
	dir := t.TempDir()
	pkgPath := filepath.Join(dir, "hire.pkg")
	if err := os.WriteFile(pkgPath, pkg.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(dir, "acme")
	if err := os.CopyFS(filepath.Join(proj, "src", "extensions"), os.DirFS(filepath.Join(src, "extensions"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "reasonr.yaml"), []byte("src: src\nbase: ../hire.pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	together, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	against, err := Load(filepath.Join(proj, "src"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []bool{false, true} {
		program := func(m *Module, linked bool) map[string]string {
			var pm *pipeline.Model
			if test {
				pm, err = m.mod.ModelWith("acme", nil)
			} else {
				pm, err = m.mod.ProductionModel("acme")
			}
			if err != nil || pm.HasErrors() {
				t.Fatalf("test %v: %v\n%s", test, err, render(pm.Module.FileSet, pm.Diagnostics).Text)
			}
			prog := lower.Program(pm.Program, pm.Info, pm.Checks)
			if linked {
				if prog, _, err = pipeline.Linked(pm, prog, schemagen.Generate(pm.Program, pm.Info)); err != nil {
					t.Fatal(err)
				}
			}
			return funcs(prog)
		}
		want, got := program(together, false), program(against, true)
		ws, gs := schemaOf(t, together, test, false), schemaOf(t, against, test, true)
		for name, x := range ws {
			if gs[name] != x {
				t.Errorf("test %v: the linked schema's %s is %s, the sources' %s", test, name, gs[name], x)
			}
		}
		for name, f := range want {
			switch g, ok := got[name]; {
			case !ok:
				t.Errorf("test %v: the linked program has no %s", test, name)
			case g != f:
				t.Errorf("test %v: %s differs:\n%s\nlinked:\n%s", test, name, f, g)
			}
		}
		for name := range got {
			if _, ok := want[name]; !ok && !strings.HasSuffix(name, "$base") {
				t.Errorf("test %v: the linked program has %s, the sources' does not", test, name)
			}
		}
	}
	m, err := against.Build(Options{Extension: "acme", Test: true})
	if err != nil {
		t.Fatal(err)
	}
	base := 0
	for _, sc := range m.Scenarios() {
		if !strings.Contains(sc.File, "extensions") {
			base++
		}
	}
	if base == 0 || len(m.Words(m.Scenarios()[0].Name)) == 0 {
		t.Errorf("no base scenarios with words in a model built against the package: %d", base)
	}
}

// funcs are a program's functions but its tests printed, each by its name,
// with the file names in place of their numbers.
func funcs(p *ir.Program) map[string]string {
	out := map[string]string{}
	for _, f := range p.Funcs {
		if f.Kind == ir.FuncTest {
			continue // a test's slots hold the fixtures of its program's tests
		}
		var b strings.Builder
		cp := *f
		cp.Blocks = nil
		for _, blk := range f.Blocks {
			nb := &ir.Block{}
			for _, in := range blk.Instrs {
				if in.File > 0 && in.File <= len(p.Files) {
					in.Aux += "@" + p.Files[in.File-1]
				}
				in.File = 0
				nb.Instrs = append(nb.Instrs, in)
			}
			cp.Blocks = append(cp.Blocks, nb)
		}
		_ = ir.Print(&b, &ir.Program{Funcs: []*ir.Func{&cp}})
		out[f.Kind.String()+" "+f.Name] = b.String()
	}
	return out
}

// schemaOf is a model's schema by item: a type's kind and identifier, a
// field's type, an index's keys, a method's kind, parameters, result,
// access and the scalars it was given.
func schemaOf(t *testing.T, m *Module, test, linked bool) map[string]string {
	var pm *pipeline.Model
	var err error
	if test {
		pm, err = m.mod.ModelWith("acme", nil)
	} else {
		pm, err = m.mod.ProductionModel("acme")
	}
	if err != nil {
		t.Fatal(err)
	}
	sc := schemagen.Generate(pm.Program, pm.Info)
	if linked {
		if _, sc, err = pipeline.Linked(pm, lower.Program(pm.Program, pm.Info, pm.Checks), sc); err != nil {
			t.Fatal(err)
		}
	}
	out := map[string]string{}
	for _, ti := range sc.Types {
		out[ti.Name] = fmt.Sprint(ti.Kind, ti.ID, sc.TypeText(model.Type{Kind: model.KindRecord, Ref: ti.IDType}), ti.Virtual, ti.Machines)
		for _, f := range ti.Fields {
			out[ti.Name+"."+f.Name] = sc.TypeText(f.Type)
		}
		for _, ix := range ti.Indexes {
			out[ti.Name+" index "+ix.Name] = fmt.Sprint(ix.Keys, ix.Unique)
		}
		for _, mi := range ti.Methods {
			if strings.HasSuffix(mi.Name, "$base") {
				continue
			}
			var ps []string
			for _, p := range mi.Params {
				ps = append(ps, p.Name+" "+sc.TypeText(p.Type))
			}
			res := ""
			if mi.Result != nil {
				res = sc.TypeText(*mi.Result)
			}
			var acc []string
			for _, a := range mi.Access {
				acc = append(acc, fmt.Sprint(a.Kind, a.Role, sc.TypeText(model.Type{Kind: model.KindID, Ref: a.Actor})))
			}
			out[ti.Name+"."+mi.Name] = fmt.Sprint(mi.Kind, ps, res, acc, mi.Public, mi.Create, mi.Prepare, mi.Reads, mi.Title, mi.Destructive, mi.Blind)
		}
	}
	return out
}
