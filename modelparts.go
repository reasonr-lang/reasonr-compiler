package reasonr

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/reasonr-lang/reasonr-compiler/internal/cli"
	"github.com/reasonr-lang/reasonr-compiler/internal/codegen"
	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/vm"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
)

// A model file is built in parts (plan 0052), each letting go of what it
// came from: the checked sources give what the file says about them, the
// interface program and the schema; lowering lets each declaration's bodies
// go once their functions are made (lower.ProgramInParts), then the
// sources and their checks go; the IR gives the bytecode, and goes; the
// program follows the file's header without a copy.

func init() {
	cli.EncodeModel = encodeModel
	cli.GenerateGo = generateGo
}

func encodeModel(dir, ext string, test, strip bool, w io.Writer) (cli.Built, error) {
	mod, err := Load(dir)
	if err != nil {
		return cli.Built{}, err
	}
	f := &modelFile{}
	bc, built, err := programOf(mod, ext, test, f)
	if err != nil || built.HasErrors {
		return built, err
	}
	if strip {
		bc = vm.Strip(bc) // its code is the compiled binary's (reasonr build --go)
	}
	if f.program, err = bytecode.Encode(bc); err != nil {
		return cli.Built{}, err
	}
	bc = nil
	return built, writeModelFile(w, f)
}

// programOf builds the program of a model of mod, in parts: f (if not nil)
// gets what the model file says about the sources.
func programOf(mod *Module, ext string, test bool, f *modelFile) (*bytecode.Program, cli.Built, error) {
	if ext != "" && !mod.has(ext) {
		return nil, cli.Built{}, fmt.Errorf("the module has no extension %q", ext)
	}
	var pm *pipeline.Model
	var err error
	if test {
		// A test model file holds the excluded base tests: a run compares
		// them with --compare (plan 0068).
		pm, err = mod.mod.ModelCompare(ext, nil)
	} else {
		pm, err = mod.mod.ProductionModel(ext)
	}
	if err != nil {
		return nil, cli.Built{}, err
	}
	var built cli.Built
	if len(pm.Diagnostics) > 0 {
		built.Diagnostics = render(mod.mod.FileSet, pm.Diagnostics).Text
	}
	if built.HasErrors = pm.HasErrors(); built.HasErrors {
		return nil, built, nil
	}
	if f != nil {
		// What the file says about the sources, from them.
		m := &Model{pm: pm, ext: pm.Program.Extension, test: !pm.Program.Production, files: map[string]string{}, perf: map[string][]string{}}
		m.index()
		if f := pm.Module.PackageFile; f != nil && m.test {
			if err := m.withPackage(f); err != nil {
				return nil, cli.Built{}, err
			}
		}
		*f = modelFile{Extension: m.ext, Test: m.test, UI: m.UI(), Scenarios: m.scenarios, Perf: m.perf, Files: m.files, Hash: m.hash}
		if m.test {
			// The scenarios in words: a run of the file shows a failed
			// test's steps as people say them, without its code (plan 0068).
			for _, sc := range m.scenarios {
				m.Words(sc.Name)
			}
			f.Words = m.words
		}
	}
	sc := schemagen.Generate(pm.Program, pm.Info)
	prog := lower.ProgramInParts(pm.Program, pm.Info, pm.Checks)
	// A customer's extension links with its package's base (plan 0068).
	prog, sc, err = pipeline.Linked(pm, prog, sc)
	if err != nil {
		return nil, cli.Built{}, fmt.Errorf("compiler fault: %w", err)
	}
	// The sources and their checks go: the IR and the schema are all the
	// bytecode needs.
	pm = nil
	if err := ir.Verify(prog); err != nil {
		return nil, cli.Built{}, fmt.Errorf("compiler fault: %w", err)
	}
	built.Funcs, built.IRHash = len(prog.Funcs), ir.Hash(prog)
	bc, err := codegen.Generate(prog, sc)
	prog = nil
	if err == nil {
		err = bytecode.Verify(bc)
	}
	if err != nil {
		return nil, cli.Built{}, fmt.Errorf("compiler fault: %w", err)
	}
	return bc, built, nil
}

// generateGo writes the Go code of a module's programs into out (reasonr
// build --go, compiler plan 0055): the base model's and each extension's,
// or the one of ext; the test programs with test.
func generateGo(dir, ext string, test bool, out string) (cli.Built, int, error) {
	mod, err := Load(dir)
	if err != nil {
		return cli.Built{}, 0, err
	}
	exts := append([]string{""}, mod.Extensions()...)
	if ext != "" {
		exts = []string{ext}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return cli.Built{}, 0, err
	}
	var all cli.Built
	n := 0
	for i, e := range exts {
		if i > 0 {
			// A program built in parts lets go of the sources' bodies: each
			// is built from the sources anew.
			if mod, err = Load(dir); err != nil {
				return all, n, err
			}
		}
		bc, built, err := programOf(mod, e, test, nil)
		all.Diagnostics = append(all.Diagnostics, built.Diagnostics...)
		all.Funcs += built.Funcs
		if err != nil || built.HasErrors {
			all.HasErrors = built.HasErrors
			return all, n, err
		}
		files, err := vm.GenerateGo(bc, vm.GoOptions{})
		if err != nil {
			return all, n, fmt.Errorf("compiler fault: %w", err)
		}
		for name, b := range files {
			if err := os.WriteFile(filepath.Join(out, name), b, 0o644); err != nil {
				return all, n, err
			}
			n++
		}
	}
	return all, n, nil
}
