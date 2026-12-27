package pipeline

import (
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/codegen"
	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/link"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Build builds the program of a model without errors: IR, schema and
// bytecode. The VM (runtime/vm) runs the program; the engine loads its
// schema and bytecode. error is a compiler failure.
func Build(m *Model) (*bytecode.Program, error) {
	return BuildIR(m, lower.Program(m.Program, m.Info, m.Checks))
}

// BuildIR builds the bytecode of model m from its IR prog (possibly
// modified: the mutation check of test impact analysis).
func BuildIR(m *Model, prog *ir.Program) (*bytecode.Program, error) {
	prog, sc, err := Linked(m, prog, schemagen.Generate(m.Program, m.Info))
	if err != nil {
		return nil, err
	}
	if err := ir.Verify(prog); err != nil {
		return nil, err
	}
	bc, err := codegen.Generate(prog, sc)
	if err != nil {
		return nil, err
	}
	return bc, bytecode.Verify(bc)
}

// Linked is a model's program and schema linked with its package's base
// (plan 0068); a model built from the sources is its own.
func Linked(m *Model, prog *ir.Program, sc *model.Schema) (*ir.Program, *model.Schema, error) {
	b := m.Module.Package
	if b == nil {
		return prog, sc, nil
	}
	bp := b.Test
	if m.Program.Production {
		bp = b.Prod
	}
	o := link.Options{Compare: m.Program.Compare}
	for _, w := range m.Program.Wraps {
		o.Wraps = append(o.Wraps, strings.TrimPrefix(strings.Replace(w, "\x00", ".", 1), "."))
	}
	for _, d := range m.Info.DeclList {
		for _, x := range d.Methods {
			if x.Kind == types.Rule && m.Program.FromExtension(x.Node) {
				o.Rules = append(o.Rules, d.Name+"."+x.Name)
			}
		}
	}
	for _, x := range m.Program.Excluded {
		o.Excluded = append(o.Excluded, x.Test.Value)
	}
	linked, err := link.Program(bp.IR, prog, o)
	if err != nil {
		return nil, nil, err
	}
	return linked, link.Schema(bp.Schema, sc), nil
}
