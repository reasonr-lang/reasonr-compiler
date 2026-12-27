package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/contract"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/surface"
)

// writeContract is reasonr build --contract -o file --extension name: the
// contract of a customer's extension with the base (plan 0068): the surface
// items it uses, its *.contract.rr tests, its exclusions.
func writeContract(path, ext, out string, stdout, stderr io.Writer) int {
	if ext == "" {
		fmt.Fprintln(stderr, "reasonr: --contract is an extension's: give --extension")
		return 2
	}
	m, code := loadModel(path, ext, false, stderr)
	if m == nil {
		return code
	}
	s := surface.Of(m.Program, m.Info)
	c := &contract.Contract{Version: contract.Version, Consumer: ext, Uses: surface.Used(m.Program, m.Info, s)}
	if f := m.Module.PackageFile; f != nil {
		c.Base = f.Hash
	}
	prefix := module.ExtensionsDir + "/" + ext + "/"
	for _, f := range m.Program.Files {
		if f.Contract && strings.HasPrefix(f.Rel, prefix) {
			c.Tests = append(c.Tests, contract.File{Rel: strings.TrimPrefix(f.Rel, prefix), Text: string(f.Src.Source())})
		}
	}
	for _, x := range m.Program.Excluded {
		c.Exclusions = append(c.Exclusions, contract.Exclusion{Test: x.Test.Value, Reason: x.Reason.Value})
	}
	data, err := c.Marshal()
	if err == nil {
		err = os.WriteFile(out, data, 0o644)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: contract %s of %s: %d surface items, %d contract test files, %d exclusions\n",
		path, out, ext, len(c.Uses), len(c.Tests), len(c.Exclusions))
	return 0
}

// contractsCmd is reasonr contracts verify|usage|show [--contracts dir]
// [path]: the owner's checks of its consumers' contracts (plan 0068).
func contractsCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "verify" && args[0] != "usage" && args[0] != "show") {
		fmt.Fprintln(stderr, "Usage: reasonr contracts verify|usage|show [--contracts dir] [path]")
		return 2
	}
	sub := args[0]
	fl := flag.NewFlagSet("contracts "+sub, flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("contracts", "", "the consumers' contracts: *.contract files, one level down too; by default contracts/ beside the sources")
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "contracts", stderr)
	if !ok {
		return 2
	}
	path, code := moduleDir(path, stderr)
	if path == "" {
		return code
	}
	if *dir == "" {
		*dir = filepath.Join(filepath.Dir(filepath.Clean(path)), "contracts")
		if _, err := os.Stat(filepath.Join(path, "contracts")); err == nil {
			*dir = filepath.Join(path, "contracts")
		}
	}
	cs, err := contract.Dir(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	if len(cs) == 0 {
		fmt.Fprintf(stderr, "reasonr: %s: no contract (*.contract)\n", *dir)
		return 2
	}
	if sub == "show" {
		for _, c := range cs {
			showContract(stdout, c)
		}
		return 0
	}
	fset := source.NewFileSet()
	mod, err := pipeline.Open(fset, path)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	base, err := mod.Model(pipeline.Base)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	if base.HasErrors() {
		_ = diag.WriteText(stderr, fset, base.Diagnostics)
		return 1
	}
	s := surface.Of(base.Program, base.Info)
	if sub == "usage" {
		return contractsUsage(stdout, s, cs)
	}
	failed := 0
	for _, c := range cs {
		var gone []string
		for _, u := range c.Uses {
			if !s.Has(u) {
				gone = append(gone, u)
			}
		}
		for _, u := range gone {
			fmt.Fprintf(stdout, "%s: uses %s, which is gone from the surface\n", c.Consumer, u)
		}
		ok := len(gone) == 0
		if len(c.Tests) > 0 {
			files := map[string]string{"trust.rr": "trust(customer)\n"}
			for _, t := range c.Tests {
				files[t.Rel] = t.Text
			}
			name := contract.ExtensionName(c.Consumer)
			diags := mod.AddExtension(name, files)
			cm, err := mod.Model(name)
			if err != nil {
				fmt.Fprintf(stderr, "reasonr: %s: %v\n", c.Consumer, err)
				return 2
			}
			diags = append(diags, cm.Diagnostics...)
			if diag.HasErrors(diags) {
				ok = false
				fmt.Fprintf(stdout, "%s: its contract tests do not build against the base:\n", c.Consumer)
				var errs []*diag.Diagnostic
				for _, d := range diags {
					if d.Severity() == diag.Error {
						errs = append(errs, d)
					}
				}
				_ = diag.WriteText(stdout, fset, errs)
			}
		}
		if ok {
			fmt.Fprintf(stdout, "%s: ok — %d surface items, %d contract test files, %d exclusions\n", c.Consumer, len(c.Uses), len(c.Tests), len(c.Exclusions))
		} else {
			failed++
		}
	}
	if failed > 0 {
		fmt.Fprintf(stdout, "FAIL: %d of %d contracts\n", failed, len(cs))
		return 1
	}
	fmt.Fprintf(stdout, "ok: %d contracts; run their tests on the engine: reasonrd test --contracts %s %s\n", len(cs), *dir, path)
	return 0
}

// contractsUsage lists the surface items no consumer uses: they may be
// deprecated and removed.
func contractsUsage(w io.Writer, s *surface.Surface, cs []*contract.Contract) int {
	used := map[string][]string{}
	for _, c := range cs {
		for _, u := range c.Uses {
			used[u] = append(used[u], c.Consumer)
		}
	}
	var unused []string
	for _, item := range s.Items() {
		if len(used[item]) == 0 {
			unused = append(unused, item)
		}
	}
	fmt.Fprintf(w, "%d of %d surface items no consumer uses (%d contracts):\n", len(unused), len(s.Items()), len(cs))
	for _, u := range unused {
		fmt.Fprintf(w, "  %s\n", u)
	}
	var names []string
	for item := range used {
		names = append(names, item)
	}
	sort.Strings(names)
	fmt.Fprintln(w, "used:")
	for _, item := range names {
		fmt.Fprintf(w, "  %s: %s\n", item, strings.Join(used[item], ", "))
	}
	return 0
}

func showContract(w io.Writer, c *contract.Contract) {
	fmt.Fprintf(w, "== %s (base %s)\n", c.Consumer, c.Base)
	fmt.Fprintf(w, "uses %d surface items:\n", len(c.Uses))
	for _, u := range c.Uses {
		fmt.Fprintf(w, "  %s\n", u)
	}
	if len(c.Exclusions) > 0 {
		fmt.Fprintln(w, "excludes the base's tests:")
		for _, x := range c.Exclusions {
			fmt.Fprintf(w, "  %q: %s\n", x.Test, x.Reason)
		}
	}
	for _, t := range c.Tests {
		fmt.Fprintf(w, "# %s\n%s", t.Rel, t.Text)
	}
}
