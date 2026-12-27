// Package pipeline is the common entry point for the CLI commands, the LSP
// and the tools: loading a module, building a model (base or with an
// extension) and all checks (RFC §28).
package pipeline

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/reasonr-lang/reasonr-compiler/internal/pkgfile"
	"github.com/reasonr-lang/reasonr-compiler/internal/project"

	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"

	"github.com/reasonr-lang/reasonr-compiler/internal/check"
	"github.com/reasonr-lang/reasonr-compiler/internal/compat"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/surface"
)

// Module is a loaded module: models with extensions are built from it.
type Module struct {
	*module.Module
	FileSet *source.FileSet
	// Diagnostics are the errors of loading and parsing files.
	Diagnostics []*diag.Diagnostic
	// Package is a package's base program when the module's base is a
	// package's declarations (plan 0068): its programs link with it;
	// PackageFile is the package.
	Package     *PackageBase
	PackageFile *pkgfile.File
}

// PackageBase is a package's base program: the production one and the
// test one.
type PackageBase struct {
	Prod, Test BaseProgram
}

// BaseProgram is a base's program and its schema.
type BaseProgram struct {
	IR     *ir.Program
	Schema *model.Schema
}

// OpenPackage loads the extensions of directory dir against the base of
// the package at pkg (plan 0068): its declarations, without bodies, and
// its programs, which the extensions' programs link with.
func OpenPackage(fset *source.FileSet, dir, pkg string) (*Module, error) {
	f, err := pkgfile.Read(pkg)
	if err != nil {
		return nil, err
	}
	base := &PackageBase{}
	for _, x := range []struct {
		in  pkgfile.Program
		out *BaseProgram
	}{{f.Prod, &base.Prod}, {f.Test, &base.Test}} {
		if x.out.IR, err = ir.Decode(x.in.IR); err != nil {
			return nil, fmt.Errorf("%s: %w", pkg, err)
		}
		if x.out.Schema, err = model.ParseSchema(x.in.Schema); err != nil {
			return nil, fmt.Errorf("%s: %w", pkg, err)
		}
	}
	m, diags, err := module.LoadWithBase(fset, os.DirFS(dir), dir, filepath.Base(pkg), f.Test.Decls, f.Tests)
	if err != nil {
		return nil, err
	}
	return &Module{Module: m, FileSet: fset, Diagnostics: diags, Package: base, PackageFile: f}, nil
}

// PackageModel builds and checks the base program a package holds (plan
// 0068): the test one with test.
func (m *Module) PackageModel(test bool) (*Model, error) {
	return m.model(m.PackageProgram(test))
}

// Model is a checked model: the base one or one with an extension.
type Model struct {
	Module  *Module
	Program *module.Program
	Info    *sema.Info
	Checks  *check.Result
	// Diagnostics are all diagnostics of the model: module loading,
	// extension assembly, names and types, model checks. Sorted.
	Diagnostics []*diag.Diagnostic
}

// Open loads a module from a directory together with the project's
// dependency modules if the directory holds the sources of a project with
// reasonr.yaml (M5).
func Open(fset *source.FileSet, dir string) (*Module, error) {
	return OpenCached(fset, os.DirFS(dir), dir, nil)
}

// OpenFS loads a module from directory dir of file system fsys.
func OpenFS(fset *source.FileSet, fsys fs.FS, dir string) (*Module, error) {
	m, diags, err := module.LoadFS(fset, fsys, dir)
	if err != nil {
		return nil, err
	}
	return &Module{Module: m, FileSet: fset, Diagnostics: diags}, nil
}

// OpenCached is like OpenFS but takes unchanged files from the parse cache
// (module.LoadCached), with the dependency modules of the project of
// directory dir. All loads with one cache share one fset.
func OpenCached(fset *source.FileSet, fsys fs.FS, dir string, cache *module.Cache) (*Module, error) {
	if pkg, err := project.BaseOf(dir); err != nil {
		return nil, err
	} else if pkg != "" {
		return OpenPackage(fset, dir, pkg) // a customer's project: the base is a package
	}
	ds, err := module.DepsOf(dir)
	if err != nil {
		return nil, err
	}
	m, diags, err := module.LoadDeps(fset, fsys, dir, ds, cache)
	if err != nil {
		return nil, err
	}
	return &Module{Module: m, FileSet: fset, Diagnostics: diags}, nil
}

// Base is the base model without an extension in the --extension flag.
const Base = "base"

// Select lists the module's models that commands with the --extension flag
// check: ext == "" gives the base model and the models of all extensions,
// Base only the base one, anything else the model of one extension. "" in
// the result is the base model.
func (m *Module) Select(ext string) []string {
	switch ext {
	case "":
		all := []string{""}
		for _, t := range m.Extensions {
			all = append(all, t.Name)
		}
		return all
	case Base:
		return []string{""}
	}
	return []string{ext}
}

// Model builds and checks a test model with an extension, with tests and
// fakes of external systems; ext == "" or Base gives the base model.
func (m *Module) Model(ext string) (*Model, error) {
	return m.model(m.Program(baseName(ext)))
}

// ModelWith builds a test model like Model, without the fakes of the real
// external systems: their queries go to their integrations.
func (m *Module) ModelWith(ext string, real []string) (*Model, error) {
	return m.model(m.ProgramWith(baseName(ext), real))
}

// ModelCompare builds a test model like ModelWith with the base tests the
// extension excludes kept: a run compares them (plan 0068). When they do
// not build with the extension, the model is ModelWith's: they are listed,
// not run.
func (m *Module) ModelCompare(ext string, real []string) (*Model, error) {
	cm, err := m.model(m.ProgramCompare(baseName(ext), real))
	if err != nil || !cm.HasErrors() || len(cm.Program.Excluded) == 0 {
		return cm, err
	}
	if wm, err := m.ModelWith(ext, real); err == nil && !wm.HasErrors() {
		return wm, nil
	}
	return cm, nil
}

// ProductionModel builds and checks a production model with an extension,
// without tests and fakes: the engine runs it outside test mode, and its
// schema is compared with the previous version.
func (m *Module) ProductionModel(ext string) (*Model, error) {
	return m.model(m.Production(baseName(ext)))
}

func baseName(ext string) string {
	if ext == Base {
		return ""
	}
	return ext
}

func (m *Module) model(p *module.Program, diags []*diag.Diagnostic, err error) (*Model, error) {
	if err != nil {
		return nil, err
	}
	all := append(append([]*diag.Diagnostic(nil), m.Diagnostics...), diags...)
	info, d := sema.Check(p)
	all = append(all, d...)
	if p.Customer() {
		// A customer's extension names only the base's surface (plan 0068).
		all = append(all, surface.Check(p, info, surface.Of(p, info))...)
	}
	if p.Extension != "" {
		all = append(all, surface.CheckContracts(p, info)...)
	}
	res := check.Analyze(p, info, check.All)
	all = append(all, res.Diagnostics...)
	if p.FromPackage() {
		all = ownWarnings(p, all)
	}
	if src := p.API(); src != nil && !diag.HasErrors(all) {
		// External API contract: the model against released versions (RFC §31.3.1).
		all = append(all, compat.API(src, schemagen.Generate(p, info), info, time.Now().Format(time.DateOnly))...)
	}
	diag.Sort(all)
	return &Model{Module: m, Program: p, Info: info, Checks: res, Diagnostics: all}, nil
}

// ownWarnings drops the warnings of an extension built against a package
// that are not in the extension's files (plan 0068): the base's are its
// owner's, and its declarations have no bodies to read.
func ownWarnings(p *module.Program, list []*diag.Diagnostic) []*diag.Diagnostic {
	out := list[:0:0]
	for _, d := range list {
		if d.Severity() == diag.Warning {
			f := p.FileAt(d.Range.Start)
			if f == nil || !strings.HasPrefix(f.Rel, module.ExtensionsDir+"/") {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}

// Load loads a module and builds a model with an extension.
func Load(fset *source.FileSet, dir, ext string) (*Model, error) {
	m, err := Open(fset, dir)
	if err != nil {
		return nil, err
	}
	return m.Model(ext)
}

// HasErrors reports whether the model has errors.
func (m *Model) HasErrors() bool { return diag.HasErrors(m.Diagnostics) }

// Graph returns the command call graph.
func (m *Model) Graph() *check.Graph {
	g, _ := m.Checks.Of(check.CallGraph).(*check.Graph)
	return g
}

// Source returns the source text of a node, or "".
func (m *Model) Source(r source.Range) string {
	if f := m.Program.FileAt(r.Start); f != nil && f.Src.Contains(r.End) {
		src := f.Src.Source()
		return string(src[f.Src.Offset(r.Start):f.Src.Offset(r.End)])
	}
	return ""
}
