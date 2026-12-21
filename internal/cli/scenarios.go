package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/tools"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// scenariosCmd is reasonr scenarios [--context C] [--lang de] [--format
// md|gherkin|json] [--affected rev] [--strict] [path]: the tests in words
// for a person to read and approve (plan 0051, G7), from the sources, with
// no engine.
func scenariosCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("scenarios", flag.ContinueOnError)
	fl.SetOutput(stderr)
	ctx := fl.String("context", "", "only the tests of this bounded context")
	lang := fl.String("lang", "", "the language of the words: the apps' texts in it")
	format := fl.String("format", "md", "md, gherkin or json")
	affected := fl.String("affected", "", "only the tests a change since this version touches (a branch, a tag, a commit)")
	strict := fl.Bool("strict", false, "fail when a step has a name without its text in the language")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *format != "md" && *format != "gherkin" && *format != "json" {
		fmt.Fprintf(stderr, "reasonr: unknown format %q\n", *format)
		return 2
	}
	path, ok := onePath(fl.Args(), "scenarios", stderr)
	if !ok {
		return 2
	}
	m, code := loadModel(path, "", false, stderr)
	if m == nil {
		return code
	}
	scs, miss := tools.Scenarios(m.Program, m.Info, uigen.Generate(m.Info), *lang)
	var selected map[string]bool
	if *affected != "" {
		dirs, err := module.Find(path)
		if err != nil || len(dirs) != 1 {
			fmt.Fprintf(stderr, "reasonr: scenarios: %s must hold one module\n", path)
			return 2
		}
		rep, err := pipeline.Impact(dirs[0], *affected, nil)
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: --affected: %v\n", err)
			return 2
		}
		selected = rep.Selected("", false)
	}
	var out []tools.Scenario
	for _, s := range scs {
		if *ctx != "" && s.Context != *ctx || selected != nil && !selected[s.Name] {
			continue
		}
		out = append(out, s)
	}
	if err := tools.WriteScenarios(stdout, out, *format); err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 1
	}
	seen := map[string]bool{}
	for _, u := range miss {
		if !seen[u.Name] {
			seen[u.Name] = true
			fmt.Fprintf(stderr, "%s:%d: warning: %s has no text in %s: the step says its name\n", u.File, u.Line, u.Name, *lang)
		}
	}
	if *strict && len(miss) > 0 {
		return 1
	}
	return 0
}
