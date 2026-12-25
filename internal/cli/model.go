package cli

import (
	"fmt"
	"io"

	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// loadModel loads one module by path and builds the model with an
// extension: the production one (without tests and fakes) or the test one.
// Diagnostics are printed to stderr. If the model cannot be built or has
// errors, it returns nil and the exit code.
func loadModel(path, ext string, production bool, stderr io.Writer) (*pipeline.Model, int) {
	return loadModelWith(path, ext, production, true, stderr)
}

// loadModelQuiet loads a model for a question about it (explain, graph,
// states, map): its errors are written, its warnings only counted —
// reasonr check is where they are read.
func loadModelQuiet(path, ext string, production bool, stderr io.Writer) (*pipeline.Model, int) {
	return loadModelWith(path, ext, production, false, stderr)
}

// moduleDir is the one module of path: a project's root gives its src
// (reasonr.yaml); "" and the exit code when path holds none or several.
func moduleDir(path string, stderr io.Writer) (string, int) {
	dirs, err := module.Find(path)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return "", 2
	}
	switch len(dirs) {
	case 0:
		fmt.Fprintf(stderr, "reasonr: %s has no *.rr files\n", path)
		return "", 2
	case 1:
		return dirs[0], 0
	default:
		fmt.Fprintf(stderr, "reasonr: %s holds several modules, name one: %v\n", path, dirs)
		return "", 2
	}
}

func loadModelWith(path, ext string, production, warnings bool, stderr io.Writer) (*pipeline.Model, int) {
	dir, code := moduleDir(path, stderr)
	if dir == "" {
		return nil, code
	}
	fset := source.NewFileSet()
	mod, err := pipeline.Open(fset, dir)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return nil, 2
	}
	model := mod.Model
	if production {
		model = mod.ProductionModel
	}
	m, err := model(ext)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return nil, 2
	}
	ds := m.Diagnostics
	if !warnings {
		var errs []*diag.Diagnostic
		for _, d := range ds {
			if d.Severity() == diag.Error {
				errs = append(errs, d)
			}
		}
		ds = errs
	}
	if len(ds) > 0 {
		if err := diag.WriteText(stderr, fset, ds); err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return nil, 2
		}
	}
	if m.HasErrors() {
		return nil, 1
	}
	return m, 0
}

// onePath returns the only path from the arguments ("." by default).
func onePath(args []string, cmd string, stderr io.Writer) (string, bool) {
	switch len(args) {
	case 0:
		return defaultPath(), true
	case 1:
		return args[0], true
	}
	fmt.Fprintf(stderr, "reasonr: %s works with one module\n", cmd)
	return "", false
}
