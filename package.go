package reasonr

import (
	"bytes"
	"cmp"
	"encoding/gob"
	"fmt"
	"io"

	"github.com/reasonr-lang/reasonr-compiler/internal/cli"
	"github.com/reasonr-lang/reasonr-compiler/internal/contract"
	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/pkgfile"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/surface"
	"github.com/reasonr-lang/reasonr-compiler/internal/tools"
)

// A package (reasonr build --package, compiler plan 0068) is a base model
// built for its customers' extensions (internal/pkgfile): they are checked,
// built and tested against it without the base's sources.

// packageScenarios are what a package says of the base's tests.
type packageScenarios struct {
	Scenarios []Scenario
	Words     map[string]map[int]string
	Courses   []Course
}

func init() { cli.EncodePackage = encodePackage }

// encodePackage writes the package of the base model of module dir to w.
func encodePackage(dir string, w io.Writer) (cli.Built, error) {
	mod, err := Load(dir)
	if err != nil {
		return cli.Built{}, err
	}
	f := &pkgfile.File{Tests: map[string]bool{}}
	var built cli.Built
	for _, test := range []bool{false, true} {
		pm, err := mod.mod.PackageModel(test)
		if err != nil {
			return cli.Built{}, err
		}
		if len(pm.Diagnostics) > 0 {
			built.Diagnostics = append(built.Diagnostics, render(mod.mod.FileSet, pm.Diagnostics).Text...)
		}
		if built.HasErrors = pm.HasErrors(); built.HasErrors {
			return built, nil
		}
		js, err := schemagen.Generate(pm.Program, pm.Info).MarshalIndent()
		if err != nil {
			return cli.Built{}, err
		}
		prog := lower.Program(pm.Program, pm.Info, pm.Checks)
		if err := ir.Verify(prog); err != nil {
			return cli.Built{}, fmt.Errorf("compiler fault: %w", err)
		}
		pp := pkgfile.Program{Decls: mod.mod.Declarations(test), IR: ir.Encode(prog), Schema: js}
		if !test {
			f.Prod = pp
			var b bytes.Buffer
			if err := surface.WriteJSON(&b, surface.Of(pm.Program, pm.Info)); err != nil {
				return cli.Built{}, err
			}
			f.Surface = b.Bytes()
			continue
		}
		f.Test = pp
		built.Funcs, built.IRHash = len(prog.Funcs), ir.Hash(prog)
		m := &Model{pm: pm, test: true, files: map[string]string{}, perf: map[string][]string{}}
		m.index()
		for _, sc := range m.scenarios {
			m.Words(sc.Name)
			f.Tests[sc.Name] = sc.Required
		}
		var b bytes.Buffer
		if err := gob.NewEncoder(&b).Encode(packageScenarios{Scenarios: m.scenarios, Words: m.words, Courses: m.courses}); err != nil {
			return cli.Built{}, err
		}
		f.Scenarios, f.Hash = b.Bytes(), m.hash
	}
	return built, pkgfile.Write(w, f)
}

// LoadWithPackage loads the extensions in directory dir against the base
// of the package at pkg (reasonr build --package): a customer's project,
// which has the base's package and not its sources (compiler plan 0068).
// Its extensions are customers': they name only the base's surface. A
// project says its package in reasonr.yaml (base:), and Load loads it so.
func LoadWithPackage(dir, pkg string) (*Module, error) {
	m, err := pipeline.OpenPackage(source.NewFileSet(), dir, pkg)
	if err != nil {
		return nil, err
	}
	return &Module{mod: m, dir: dir}, nil
}

// withPackage adds the base's scenarios of the package to a model built
// against it: the base's tests run in its program, the extension's
// exclusions listed.
func (m *Model) withPackage(f *pkgfile.File) error {
	var ps packageScenarios
	if err := gob.NewDecoder(bytes.NewReader(f.Scenarios)).Decode(&ps); err != nil {
		return fmt.Errorf("package: %w", err)
	}
	excl := map[string]*Exclusion{}
	p, fset := m.pm.Program, m.pm.Module.FileSet
	for _, x := range p.Excluded {
		if p.ExcludedTests[x] != nil {
			continue
		}
		pos := fset.Position(x.Pos())
		excl[x.Test.Value] = &Exclusion{Reason: x.Reason.Value, Extension: p.Extension, File: pos.Filename, Line: pos.Line}
	}
	base := make([]Scenario, 0, len(ps.Scenarios))
	for _, sc := range ps.Scenarios {
		sc.Excluded = excl[sc.Name]
		base = append(base, sc)
	}
	m.scenarios = append(base, m.scenarios...)
	m.courses = append(ps.Courses, m.courses...)
	words := map[string]map[int]string{}
	for name, w := range ps.Words {
		words[name] = w
	}
	if scs, _ := tools.Scenarios(m.pm.Program, m.pm.Info, m.UI(), ""); scs != nil {
		for _, sc := range scs {
			by := map[int]string{}
			for _, st := range sc.Steps {
				if _, ok := by[st.Line]; !ok {
					by[st.Line] = cmp.Or(st.Said, st.Word) + " " + st.Text
				}
			}
			words[sc.Name] = by
		}
	}
	m.wordsOnce.Do(func() {})
	m.words = words
	return nil
}

// AddContracts adds the contracts in directory dir to the module (compiler
// plan 0068): each consumer's contract tests as an extension
// contract-<consumer> of the base, which a test run builds and runs. It
// returns the extensions' names and the contracts' problems: the surface
// items a contract uses that the base no longer has.
func (m *Module) AddContracts(dir string) (names, problems []string, err error) {
	cs, err := contract.Dir(dir)
	if err != nil {
		return nil, nil, err
	}
	base, err := m.mod.Model(pipeline.Base)
	if err != nil {
		return nil, nil, err
	}
	s := surface.Of(base.Program, base.Info)
	for _, c := range cs {
		for _, u := range c.Uses {
			if !s.Has(u) {
				problems = append(problems, c.Consumer+": uses "+u+", which is gone from the surface")
			}
		}
		if len(c.Tests) == 0 {
			continue
		}
		files := map[string]string{"trust.rr": "trust(customer)\n"}
		for _, t := range c.Tests {
			files[t.Rel] = t.Text
		}
		name := contract.ExtensionName(c.Consumer)
		m.mod.Diagnostics = append(m.mod.Diagnostics, m.mod.AddExtension(name, files)...)
		names = append(names, name)
	}
	return names, problems, nil
}
