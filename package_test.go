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
	if bytes.Contains(pkg.Bytes(), []byte("The one refusal every channel goes through")) {
		t.Error("the package holds the ## of a private command")
	}
	if !bytes.Contains(pkg.Bytes(), []byte("A recruiter refuses the candidate")) {
		t.Error("the package lost the ## of a public command")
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

// TestPackagePrepare: an addition to a base command that begins with
// prepare is E1016 built against the package as with the sources — never
// a fault of the build (compiler plan 0068).
func TestPackagePrepare(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(base, "contexts", "Hiring", "request.rr"), `role recruiter

value Limit
  amount int

aggregate Policy
  id uuid
  cap int

  @create
  command(recruiter) Open(amount int)
    opened(amount: amount)

  event opened(amount int)
    cap = amount

  query limitOf(policyId Policy.Id) Limit
    let p = [policyId]
    return Limit(amount: p?.cap ?? 0)

aggregate Request
  id uuid
  limit int

  command(recruiter) Submit(policy Policy.Id)
    prepare
      let l Limit = Policy.limitOf(policyId: policy)
    submitted(cap: l.amount)

  event submitted(cap int)
    limit = cap
`)
	var pkg bytes.Buffer
	if b, err := encodePackage(base, &pkg); err != nil || b.HasErrors {
		t.Fatalf("package: %v %s", err, b.Diagnostics)
	}
	proj := filepath.Join(dir, "acme")
	write(filepath.Join(dir, "base.pkg"), pkg.String())
	write(filepath.Join(proj, "reasonr.yaml"), "src: src\nbase: ../base.pkg\n")
	write(filepath.Join(proj, "src", "extensions", "acme", "contexts", "Hiring", "note.rr"), `trust(customer)

extend Request
  in Submit(note string?)
    if note == "no"
      badNote()
      return

  error badNote
`)
	for _, args := range [][]string{{"check", proj}, {"build", "--extension", "acme", "-o", filepath.Join(dir, "acme.rrm"), proj}} {
		var out, errOut strings.Builder
		code := Command(args, &out, &errOut)
		if code != 1 || !strings.Contains(out.String()+errOut.String(), "E1016: Request.Submit: it begins with prepare") {
			t.Errorf("%s: code %d, want 1 with E1016:\n%s%s", args[0], code, out.String(), errOut.String())
		}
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

// TestContracts: a customer's contract says what its extension uses of the
// surface and holds its contract tests; the owner's check passes on the
// base and names the consumer when the base drops what it uses (compiler
// plan 0068).
func TestContracts(t *testing.T) {
	dir := t.TempDir()
	contracts := filepath.Join(dir, "contracts")
	if err := os.Mkdir(contracts, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join("testdata", "hire")
	var out, errOut strings.Builder
	file := filepath.Join(contracts, "acme.contract")
	if code := Command([]string{"build", "--contract", "--extension", "acme", "-o", file, src}, &out, &errOut); code != 0 {
		t.Fatalf("build --contract: %d %s", code, errOut.String())
	}
	data, _ := os.ReadFile(file)
	for _, want := range []string{`"Hiring.Application.RejectFromHris"`, `"role recruiter"`, `"slot Hiring.Applications.columns"`, `expect.contract.rr`, `"acme asks a justification after an interview"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %s in the contract:\n%s", want, data)
		}
	}
	out.Reset()
	if code := Command([]string{"contracts", "verify", "--contracts", contracts, src}, &out, &errOut); code != 0 {
		t.Fatalf("verify: %d %s %s", code, out.String(), errOut.String())
	}
	changed := filepath.Join(dir, "changed")
	if err := os.CopyFS(changed, os.DirFS(filepath.Join(src, "contexts"))); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(dir, "changed-root", "apps"), os.DirFS(filepath.Join(src, "apps"))); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "changed-root")
	if err := os.Rename(changed, filepath.Join(root, "contexts")); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(root, "contexts", "Hiring", "application.rr")
	text, _ := os.ReadFile(app)
	if err := os.WriteFile(app, []byte(strings.ReplaceAll(string(text), "RejectFromHris", "RejectFromHr")), 0o644); err != nil {
		t.Fatal(err)
	}
	test := filepath.Join(root, "contexts", "Hiring", "application.test.rr")
	text, _ = os.ReadFile(test)
	_ = os.WriteFile(test, []byte(strings.ReplaceAll(string(text), "RejectFromHris", "RejectFromHr")), 0o644)
	out.Reset()
	if code := Command([]string{"contracts", "verify", "--contracts", contracts, root}, &out, &errOut); code != 1 {
		t.Fatalf("verify of a changed base: %d %s %s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "acme: uses Hiring.Application.RejectFromHris, which is gone from the surface") {
		t.Errorf("verify does not name the consumer:\n%s", out.String())
	}
	out.Reset()
	if code := Command([]string{"contracts", "usage", "--contracts", contracts, src}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "Hiring.Application.Offer") {
		t.Errorf("usage: %d %s", code, out.String())
	}
}

// TestUpgradeCheck: reasonr upgrade check says what a new base package
// changes for a customer's extension: a surface item it uses gone, its
// build, a field the base took from it (compiler plan 0068).
func TestUpgradeCheck(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("testdata", "hire")
	pkg := func(base, name string) string {
		var b bytes.Buffer
		built, err := encodePackage(base, &b)
		if err != nil || built.HasErrors {
			t.Fatalf("package: %v %s", err, built.Diagnostics)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	pkg(src, "hire.pkg")
	proj := filepath.Join(dir, "acme")
	if err := os.CopyFS(filepath.Join(proj, "src", "extensions"), os.DirFS(filepath.Join(src, "extensions"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "reasonr.yaml"), []byte("src: src\nbase: ../hire.pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v2 := filepath.Join(dir, "v2")
	for _, part := range []string{"contexts", "apps"} {
		if err := os.CopyFS(filepath.Join(v2, part), os.DirFS(filepath.Join(src, part))); err != nil {
			t.Fatal(err)
		}
	}
	app := filepath.Join(v2, "contexts", "Hiring", "application.rr")
	text, _ := os.ReadFile(app)
	changed := strings.Replace(string(text), "  rejectedAt timestamp?\n", "  rejectedAt timestamp?\n  @was(acme.justification)\n  justification string?\n", 1)
	if err := os.WriteFile(app, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	newPkg := pkg(v2, "hire-v2.pkg")
	var out, errOut strings.Builder
	code := Command([]string{"upgrade", "check", newPkg, filepath.Join(proj, "src")}, &out, &errOut)
	if code != 1 {
		t.Fatalf("upgrade check: %d\n%s\n%s", code, out.String(), errOut.String())
	}
	for _, want := range []string{"it does not build against the new base", "the base took it from the extension (@was(acme.justification))", "reasonrd test --compare --upgrade"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
	out.Reset()
	if code := Command([]string{"upgrade", "check", filepath.Join(dir, "hire.pkg"), filepath.Join(proj, "src")}, &out, &errOut); code != 0 {
		t.Errorf("upgrade check to the same base: %d\n%s", code, out.String())
	}
}
