package cli

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
)

// specsCmd is reasonr specs [--format text|json] [path]: the OpenSpec
// specification of the model's repository traced to its acceptance tests
// (plan 0038, §4): a scenario of the living specs or of an open change
// (openspec/specs/**/spec.md, openspec/changes/<change>/specs/**/spec.md)
// is a test of the same name. It fails on a scenario without its test and
// on a test that names no scenario.
func specsCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("specs", flag.ContinueOnError)
	fl.SetOutput(stderr)
	format := fl.String("format", "text", "text or json")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "specs", stderr)
	if !ok {
		return 2
	}
	dirs, err := module.Find(path)
	if err != nil || len(dirs) != 1 {
		fmt.Fprintf(stderr, "reasonr: specs: %s must hold one module\n", path)
		return 2
	}
	root := openSpecDir(dirs[0])
	if root == "" {
		fmt.Fprintf(stderr, "reasonr: specs: no openspec/ beside %s or above it\n", dirs[0])
		return 2
	}
	scenarios, err := Scenarios(root)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: specs: %v\n", err)
		return 2
	}
	m, code := loadModel(path, "", false, io.Discard)
	if m == nil {
		return code
	}
	tests := map[string]bool{}
	for _, d := range m.Program.Decls {
		if td, ok := d.(*ast.TestDecl); ok && !td.Demo && td.Name != nil {
			tests[td.Name.Value] = true
		}
	}
	rep := Trace{Scenarios: len(scenarios), Tests: len(tests)}
	named := map[string]bool{}
	for _, s := range scenarios {
		named[s.Name] = true
		if !tests[s.Name] {
			rep.Untested = append(rep.Untested, s)
		}
	}
	for t := range tests {
		if !named[t] {
			rep.Unnamed = append(rep.Unnamed, t)
		}
	}
	sort.Strings(rep.Unnamed)
	if *format == "json" {
		out, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Fprintln(stdout, string(out))
	} else {
		for _, s := range rep.Untested {
			fmt.Fprintf(stdout, "%s:%d: the scenario %q has no test\n", s.File, s.Line, s.Name)
		}
		for _, t := range rep.Unnamed {
			fmt.Fprintf(stdout, "the test %q names no scenario\n", t)
		}
		fmt.Fprintf(stdout, "%d scenarios, %d tests: %d without a test, %d without a scenario\n", rep.Scenarios, rep.Tests, len(rep.Untested), len(rep.Unnamed))
	}
	if len(rep.Untested)+len(rep.Unnamed) > 0 {
		return 1
	}
	return 0
}

// Trace is reasonr specs' report.
type Trace struct {
	Scenarios int        `json:"scenarios"`
	Tests     int        `json:"tests"`
	Untested  []Scenario `json:"untested,omitempty"`
	Unnamed   []string   `json:"unnamed,omitempty"`
}

// Scenario is an OpenSpec scenario: its name, where it is, its change ("" —
// the living specs).
type Scenario struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Change string `json:"change,omitempty"`
}

// openSpecDir is the openspec/ directory of the module's repository: in
// the module's directory or above it.
func openSpecDir(dir string) string {
	abs, _ := filepath.Abs(dir)
	for d := abs; ; d = filepath.Dir(d) {
		if fi, err := os.Stat(filepath.Join(d, "openspec")); err == nil && fi.IsDir() {
			return filepath.Join(d, "openspec")
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil || filepath.Dir(d) == d {
			return ""
		}
	}
}

// Scenarios are the scenarios of the living specs and of the open changes
// (not the archived ones); a change's REMOVED requirements' scenarios are
// left out.
func Scenarios(root string) ([]Scenario, error) {
	var out []Scenario
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "archive" {
			return filepath.SkipDir
		}
		if d.IsDir() || d.Name() != "spec.md" {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		change := ""
		if parts := strings.Split(filepath.ToSlash(rel), "/"); len(parts) > 1 && parts[0] == "changes" {
			change = parts[1]
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		removed := false
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "## ") {
				removed = strings.Contains(strings.ToUpper(line), "REMOVED")
			}
			if name, ok := strings.CutPrefix(line, "#### Scenario:"); ok && !removed {
				out = append(out, Scenario{Name: strings.TrimSpace(name), File: filepath.Join(filepath.Base(root), rel), Line: n, Change: change})
			}
		}
		return sc.Err()
	})
	return out, err
}
