package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/compat"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/surface"
)

// upgradeCmd is reasonr upgrade check [--extension name] new.pkg [path]:
// what a new version of the base's package changes for a customer's
// extension (plan 0068) — the surface items it uses that change or go,
// whether it builds, the data that must move, whether a downgrade stays
// possible. The tests whose result changes: reasonrd test --upgrade.
func upgradeCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "check" {
		fmt.Fprintln(stderr, "Usage: reasonr upgrade check [--extension name] new.pkg [path]")
		return 2
	}
	fl := flag.NewFlagSet("upgrade check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	ext := fl.String("extension", "", "the extension; by default the project's only one")
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	if fl.NArg() < 1 || fl.NArg() > 2 {
		fmt.Fprintln(stderr, "Usage: reasonr upgrade check [--extension name] new.pkg [path]")
		return 2
	}
	newPkg := fl.Arg(0)
	path, ok := onePath(fl.Args()[1:], "upgrade check", stderr)
	if !ok {
		return 2
	}
	path, code := moduleDir(path, stderr)
	if path == "" {
		return code
	}
	cur, err := pipeline.Open(source.NewFileSet(), path)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	if cur.PackageFile == nil {
		fmt.Fprintf(stderr, "reasonr: %s is built with the base's sources: upgrade check is a customer's project's, with base: <package> in reasonr.yaml\n", path)
		return 2
	}
	if *ext == "" {
		if len(cur.Extensions) != 1 {
			fmt.Fprintln(stderr, "reasonr: name the extension: --extension")
			return 2
		}
		*ext = cur.Extensions[0].Name
	}
	next, err := pipeline.OpenPackage(source.NewFileSet(), path, newPkg)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	oldS, err1 := surface.Parse(cur.PackageFile.Surface)
	newS, err2 := surface.Parse(next.PackageFile.Surface)
	if err1 != nil || err2 != nil {
		fmt.Fprintf(stderr, "reasonr: a package's surface: %v %v\n", err1, err2)
		return 2
	}
	om, err := cur.ProductionModel(*ext)
	if err != nil || om.HasErrors() {
		fmt.Fprintf(stderr, "reasonr: the extension does not build against its package now: %v\n", err)
		return 1
	}
	used := surface.Used(om.Program, om.Info, oldS)
	inUse := func(item string) bool {
		for _, u := range used {
			if item == u || strings.HasPrefix(item, u+".") {
				return true
			}
		}
		return false
	}
	fmt.Fprintf(stdout, "%s: extension %s, base %s → %s (%s)\n", path, *ext, cur.PackageFile.Hash, next.PackageFile.Hash, filepath.Base(newPkg))
	problems := 0
	var changes []surface.Change
	for _, c := range surface.Compare(oldS, newS) {
		if inUse(c.Item) {
			changes = append(changes, c)
		}
	}
	fmt.Fprintf(stdout, "\nthe surface it uses: %d of %d items changed or gone\n", len(changes), len(used))
	for _, c := range changes {
		fmt.Fprintf(stdout, "  %s: %s\n", c.Item, c.What)
	}
	problems += len(changes)
	nm, err := next.ProductionModel(*ext)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	var errs []*diag.Diagnostic
	for _, d := range nm.Diagnostics {
		if d.Severity() == diag.Error {
			errs = append(errs, d)
		}
	}
	if len(errs) == 0 {
		fmt.Fprintln(stdout, "\nit builds against the new base")
	} else {
		problems += len(errs)
		fmt.Fprintf(stdout, "\nit does not build against the new base: %d errors\n", len(errs))
		_ = diag.WriteText(stdout, nm.Module.FileSet, errs)
		for _, d := range errs {
			if d.Code() == diag.E1003.Code {
				fmt.Fprintln(stdout, "  a field the base adds with the name of the extension's: the owner marks the base's @was(<extension>.<field>) and its values stay; or the extension renames its own")
				break
			}
		}
	}
	if len(errs) == 0 {
		oldSc, newSc := linkedSchema(om), linkedSchema(nm)
		if oldSc != nil && newSc != nil {
			data := compat.CheckSchema(oldSc, newSc)
			fmt.Fprintf(stdout, "\nthe stored data: %s\n", count(len(data), "change that needs a migration", "no change needs a migration"))
			_ = diag.WriteText(stdout, nm.Module.FileSet, data)
			problems += len(data)
			back := compat.CheckSchema(newSc, oldSc)
			if len(back) == 0 {
				fmt.Fprintln(stdout, "\na downgrade stays possible after people save data with the new version")
			} else {
				fmt.Fprintln(stdout, "\nno downgrade once people save data with the new version: the old one cannot read")
				_ = diag.WriteText(stdout, nm.Module.FileSet, back)
			}
		}
	}
	fmt.Fprintf(stdout, "\nthe tests whose result changes: reasonrd test --compare --upgrade %s %s\n", newPkg, path)
	if problems > 0 {
		return 1
	}
	return 0
}

// linkedSchema is a model's schema linked with its package's base.
func linkedSchema(m *pipeline.Model) *model.Schema {
	_, sc, err := pipeline.Linked(m, lower.Program(m.Program, m.Info, m.Checks), schemagen.Generate(m.Program, m.Info))
	if err != nil {
		return nil
	}
	return sc
}

func count(n int, what, none string) string {
	switch n {
	case 0:
		return none
	case 1:
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
