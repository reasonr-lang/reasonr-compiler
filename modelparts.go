package reasonr

import (
	"fmt"
	"io"

	"github.com/tycheg/reasonr-compiler/internal/cli"
	"github.com/tycheg/reasonr-compiler/internal/codegen"
	"github.com/tycheg/reasonr-compiler/internal/ir"
	"github.com/tycheg/reasonr-compiler/internal/lower"
	"github.com/tycheg/reasonr-compiler/internal/pipeline"
	"github.com/tycheg/reasonr-compiler/internal/runtime/bytecode"
	"github.com/tycheg/reasonr-compiler/internal/schemagen"
)

// A model file is built in parts (plan 0052), each letting go of what it
// came from: the checked sources give what the file says about them, the
// interface program and the schema; lowering lets each declaration's bodies
// go once their functions are made (lower.ProgramInParts), then the
// sources and their checks go; the IR gives the bytecode, and goes; the
// program follows the file's header without a copy.

func init() {
	cli.EncodeModel = func(dir, ext string, test bool, w io.Writer) (cli.Built, error) {
		return encodeModel(dir, ext, test, w)
	}
}

func encodeModel(dir, ext string, test bool, w io.Writer) (cli.Built, error) {
	mod, err := Load(dir)
	if err != nil {
		return cli.Built{}, err
	}
	if ext != "" && !mod.has(ext) {
		return cli.Built{}, fmt.Errorf("the module has no extension %q", ext)
	}
	var pm *pipeline.Model
	if test {
		pm, err = mod.mod.ModelWith(ext, nil)
	} else {
		pm, err = mod.mod.ProductionModel(ext)
	}
	if err != nil {
		return cli.Built{}, err
	}
	var built cli.Built
	if len(pm.Diagnostics) > 0 {
		built.Diagnostics = render(mod.mod.FileSet, pm.Diagnostics).Text
	}
	if built.HasErrors = pm.HasErrors(); built.HasErrors {
		return built, nil
	}
	// What the file says about the sources, from them.
	m := &Model{pm: pm, ext: pm.Program.Extension, test: !pm.Program.Production, files: map[string]string{}, perf: map[string][]string{}}
	m.index()
	f := &modelFile{Extension: m.ext, Test: m.test, UI: m.UI(), Scenarios: m.scenarios, Perf: m.perf, Files: m.files, Hash: m.hash}
	sc := schemagen.Generate(pm.Program, pm.Info)
	prog := lower.ProgramInParts(pm.Program, pm.Info, pm.Checks)
	// The sources and their checks go: the IR and the schema are all the
	// bytecode needs.
	m.pm, pm, mod = nil, nil, nil
	if err := ir.Verify(prog); err != nil {
		return cli.Built{}, fmt.Errorf("compiler fault: %w", err)
	}
	built.Funcs, built.IRHash = len(prog.Funcs), ir.Hash(prog)
	bc, err := codegen.Generate(prog, sc)
	prog = nil
	if err == nil {
		err = bytecode.Verify(bc)
	}
	if err != nil {
		return cli.Built{}, fmt.Errorf("compiler fault: %w", err)
	}
	if f.program, err = bytecode.Encode(bc); err != nil {
		return cli.Built{}, err
	}
	bc = nil
	return built, writeModelFile(w, f)
}
