package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tycheg/reasonr-compiler/internal/compat"
	"github.com/tycheg/reasonr-compiler/internal/diag"
	"github.com/tycheg/reasonr-compiler/internal/model"
	"github.com/tycheg/reasonr-compiler/internal/module"
	"github.com/tycheg/reasonr-compiler/internal/parser"
	"github.com/tycheg/reasonr-compiler/internal/pipeline"
	"github.com/tycheg/reasonr-compiler/internal/schemagen"
	"github.com/tycheg/reasonr-compiler/internal/source"
)

// checkCmd is reasonr check [--extension name] [--against schema.json] [--format text|json] [path ...].
func checkCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	format := fl.String("format", "text", "output format: text or json")
	ext := fl.String("extension", "", "check only the model with an extension (the base model and extensions/<name>/), or base for the base one only; all by default")
	againstPath := fl.String("against", "", "compare the model with the schema of a previous version (reasonr build --dump-schema)")
	textLangs := fl.String("texts", "", "fail on a text missing or stale in these languages, comma-separated (plan 0053, U2): what reasonr texts check reports")
	textApps := fl.String("texts-app", "", "with --texts: only the texts of these apps")
	sloList := fl.Bool("slo", false, "list the public commands and queries without an objective (@slo): the environment's default applies to them")
	var againstUI []releaseUI
	fl.Func("against-ui", "compare the model's primitives with a previous release's UI (reasonr build --dump-ui), whose apps phones still run (compiler plan 0046); repeated for each release, the file's name naming it", func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var ui model.UI
		if err := json.Unmarshal(data, &ui); err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		againstUI = append(againstUI, releaseUI{strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), &ui})
		return nil
	})
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if len(againstUI) > 0 && *ext == "" {
		*ext = pipeline.Base
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "reasonr: unknown format %q\n", *format)
		return 2
	}
	var against *model.Schema
	if *againstPath != "" {
		// The schema is of one model: without --extension the base one is compared.
		if *ext == "" {
			*ext = pipeline.Base
		}
		data, err := os.ReadFile(*againstPath)
		if err == nil {
			against, err = model.ParseSchema(data)
		}
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	}

	paths := fl.Args()
	if len(paths) == 0 {
		paths = []string{defaultPath()}
	}
	fset := source.NewFileSet()
	var all []*diag.Diagnostic
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
		if !info.IsDir() {
			src, err := os.ReadFile(path)
			if err != nil {
				fmt.Fprintf(stderr, "reasonr: %v\n", err)
				return 2
			}
			_, diags := parser.ParseFile(fset, filepath.ToSlash(path), src)
			all = append(all, diags...)
			continue
		}
		dirs, err := module.Find(path)
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
		if len(dirs) == 0 {
			fmt.Fprintf(stderr, "reasonr: %s has no *.rr files\n", path)
			return 2
		}
		if (against != nil || len(againstUI) > 0) && (len(dirs) > 1 || len(paths) > 1) {
			fmt.Fprintln(stderr, "reasonr: --against and --against-ui compare one module")
			return 2
		}
		for _, dir := range dirs {
			diags, err := checkModule(fset, dir, *ext, against, againstUI)
			if err != nil {
				fmt.Fprintf(stderr, "reasonr: %v\n", err)
				return 2
			}
			all = append(all, diags...)
		}
	}
	diag.Sort(all)
	if *sloList && !diag.HasErrors(all) {
		return listSLO(paths, *ext, *format, stdout, stderr)
	}

	var err error
	if *format == "json" {
		err = diag.WriteJSON(stdout, fset, all)
	} else {
		err = diag.WriteText(stdout, fset, all)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	if diag.HasErrors(all) {
		return 1
	}
	if *textLangs != "" {
		path, ok := onePath(paths, "check --texts", stderr)
		if !ok {
			return 2
		}
		m, code := loadModel(path, "", false, io.Discard)
		if m == nil {
			return code
		}
		return checkTexts(m, splitList(*textLangs), splitList(*textApps), stdout)
	}
	return 0
}

// releaseUI is a previous release's UI, named.
type releaseUI struct {
	release string
	ui      *model.UI
}

// checkModule loads a module, builds the models ext (pipeline.Select) and
// checks them; against is the schema of a previous version for the
// compatibility check, or nil; againstUI the UIs of the releases whose apps
// still run.
func checkModule(fset *source.FileSet, dir, ext string, against *model.Schema, againstUI []releaseUI) ([]*diag.Diagnostic, error) {
	m, err := pipeline.Open(fset, dir)
	if err != nil {
		return nil, err
	}
	var diags []*diag.Diagnostic
	for _, t := range m.Select(ext) {
		model, err := m.Model(t)
		if err != nil {
			return nil, err
		}
		diags = append(diags, model.Diagnostics...)
		// Compatibility is compared only for a model without errors and only
		// for the production program: tests and fakes are not in the schema.
		if (against != nil || len(againstUI) > 0) && !model.HasErrors() {
			prod, err := m.ProductionModel(t)
			if err != nil {
				return nil, err
			}
			if against != nil {
				diags = append(diags, compat.Check(against, prod.Program, prod.Info)...)
			}
			for _, r := range againstUI {
				diags = append(diags, compat.CheckUI(r.release, r.ui, prod.Info)...)
			}
		}
	}
	return dedupe(diags), nil
}

// dedupe removes repeats: models with extensions include the base files, and
// errors in them are found when each model is checked.
func dedupe(list []*diag.Diagnostic) []*diag.Diagnostic {
	type key struct {
		code diag.Code
		r    source.Range
		msg  string
	}
	seen := map[key]bool{}
	out := list[:0]
	for _, d := range list {
		k := key{d.Code(), d.Range, d.Message()}
		if !seen[k] {
			seen[k] = true
			out = append(out, d)
		}
	}
	return out
}

// listSLO prints the public commands and queries without @slo (compiler
// plan 0048, §6): the alerts of the environment's default watch them.
func listSLO(paths []string, ext, format string, stdout, stderr io.Writer) int {
	type call struct {
		Method string `json:"method"`
		Kind   string `json:"kind"`
	}
	var missing []call
	total := 0
	for _, path := range paths {
		m, code := loadModel(path, ext, false, stderr)
		if m == nil {
			return code
		}
		s := schemagen.Generate(m.Program, m.Info)
		for i := range s.Types {
			ti := &s.Types[i]
			for j := range ti.Methods {
				mi := &ti.Methods[j]
				if !mi.Public || mi.Generated || mi.Kind != model.MethodCommand && mi.Kind != model.MethodQuery {
					continue
				}
				total++
				if len(mi.SLO) == 0 {
					missing = append(missing, call{ti.Name + "." + mi.Name, mi.Kind.String()})
				}
			}
		}
	}
	if format == "json" {
		data, _ := json.MarshalIndent(map[string]any{"calls": total, "withoutSLO": missing}, "", "  ")
		_, _ = stdout.Write(append(data, '\n'))
		return 0
	}
	fmt.Fprintf(stdout, "%d of %d public commands and queries have no @slo (the environment's default applies):\n", len(missing), total)
	for _, c := range missing {
		fmt.Fprintf(stdout, "  %s %s\n", c.Kind, c.Method)
	}
	return 0
}
