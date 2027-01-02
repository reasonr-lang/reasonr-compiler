package reasonr

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/compat"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/vm"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/tools"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// Model is a built model: the program the interpreter runs and what the
// engine asks about it. It is safe for concurrent calls.
type Model struct {
	// pm is the checked model when it is built from the sources; nil when
	// it is read from a model file (Open).
	pm   *pipeline.Model
	bc   *bytecode.Program
	mach *vm.Machine
	ext  string
	test bool

	scenarios []Scenario
	courses   []Course
	perf      map[string][]string // the source texts of performance checks by test
	files     map[string]string
	hash      string

	uiOnce sync.Once
	ui     *UI

	hashOnce sync.Once
	progHash string

	wordsOnce sync.Once
	words     map[string]map[int]string // the tests' steps in words by test, then line
}

var _ Interpreter = (*Model)(nil)

func newModel(pm *pipeline.Model) (*Model, error) {
	bc, err := pipeline.Build(pm)
	if err != nil {
		return nil, fmt.Errorf("compiler fault: %w", err)
	}
	mach, err := vm.New(bc, vm.DefaultLimits)
	if err != nil {
		return nil, fmt.Errorf("compiler fault: %w", err)
	}
	m := &Model{pm: pm, bc: bc, mach: mach, ext: pm.Program.Extension, test: !pm.Program.Production,
		files: map[string]string{}, perf: map[string][]string{}}
	m.index()
	return m, nil
}

// index fills what the engine asks about the sources: the scenarios, the
// performance checks, the files and their hash.
func (m *Model) index() {
	p, fset := m.pm.Program, m.pm.Module.FileSet
	var tests []*ast.TestDecl
	for _, d := range p.Decls {
		if c, ok := d.(*ast.CourseDecl); ok {
			co := Course{Name: c.Name.Value, Role: c.Role.Name}
			for _, l := range c.Lessons {
				co.Lessons = append(co.Lessons, l.Value)
			}
			m.courses = append(m.courses, co)
			continue
		}
		if t, ok := d.(*ast.TestDecl); ok {
			tests = append(tests, t)
		}
	}
	// The excluded base tests are listed with their exclusions; they are in
	// the program only when it is built to compare.
	excluded := map[*ast.TestDecl]*Exclusion{}
	for _, x := range p.Excluded {
		t := p.ExcludedTests[x]
		if t == nil {
			continue // a package's base test (withPackage)
		}
		pos := fset.Position(x.Pos())
		excluded[t] = &Exclusion{Reason: x.Reason.Value, Extension: p.Extension, File: pos.Filename, Line: pos.Line}
		if !p.Compare {
			tests = append(tests, t)
		}
	}
	for _, t := range tests {
		pos, e := fset.Position(t.Pos()), fset.Position(t.End())
		end := e.Line
		if e.Column == 1 && end > pos.Line {
			end-- // the end is at the start of the next line
		}
		s := Scenario{Name: t.Name.Value, File: pos.Filename, Line: pos.Line, End: end,
			Required: t.Required.IsValid(), Excluded: excluded[t]}
		if t.Pending != nil {
			s.Pending = t.Pending.Value
		}
		if t.Lesson != nil {
			s.Lesson = t.Lesson.Value
			s.Hints = map[int]string{}
			var steps []ast.TestStep
			if t.Given != nil {
				steps = append(steps, t.Given.Steps...)
			}
			if t.When != nil {
				steps = append(steps, t.When.Steps...)
			}
			for _, st := range steps {
				if c, ok := st.(*ast.TestCall); ok && c.Doc != nil {
					line := fset.Position(c.Pos()).Line
					base, by := splitHint(c.Doc.Text())
					s.Hints[line] = base
					for lang, text := range by {
						if s.Translated == nil {
							s.Translated = map[string]map[int]string{}
						}
						if s.Translated[lang] == nil {
							s.Translated[lang] = map[int]string{}
						}
						s.Translated[lang][line] = text
					}
				}
			}
		}
		if f := p.FileAt(t.Pos()); f != nil {
			switch {
			case t.Demo:
				s.Kind = ScenarioDemo
			case f.Perf:
				s.Kind = ScenarioPerf
				if t.Then != nil {
					checks := make([]string, len(t.Then.Items))
					for i, it := range t.Then.Items {
						checks[i] = m.pm.Source(source.Range{Start: it.Pos(), End: it.End()})
					}
					m.perf[s.Name] = checks
				}
			}
		}
		m.scenarios = append(m.scenarios, s)
	}
	files := slices.Clone(p.Files)
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
	h := sha256.New()
	for _, f := range files {
		m.files[f.Rel] = f.Name
		fmt.Fprintf(h, "%s\x00%d\x00", f.Rel, f.Src.Size())
		h.Write(f.Src.Source())
	}
	m.hash = hex.EncodeToString(h.Sum(nil)[:12])
}

// Extension is the model's extension; "" is the base model.
func (m *Model) Extension() string { return m.ext }

// Test reports whether it is the test program: with tests, scenarios and
// fakes.
func (m *Model) Test() bool { return m.test }

// Schema is the storage and API schema of the model (RFC §30.5).
func (m *Model) Schema() *Schema { return m.bc.Schema }

// AggregateSearches are the functions that search the aggregates of
// events (plan 0047): a store must keep the analytics rows for them.
func (m *Model) AggregateSearches() []string {
	var out []string
	for i := range m.bc.Funcs {
		if f := &m.bc.Funcs[i]; len(f.Aggs) > 0 {
			out = append(out, f.Name)
		}
	}
	return out
}

// Rollups builds the templates of the model's rollups (plan 0047, A7).
func (m *Model) Rollups(ctx context.Context, a *Arena) ([]RollupSpec, error) {
	return m.mach.Rollups(ctx, a)
}

// Execute runs a command and returns its unit of work (RFC §30.2).
func (m *Model) Execute(ctx context.Context, call CommandCall, env Env) (*Outcome, error) {
	return m.mach.Execute(ctx, call, env)
}

// Query runs a query.
func (m *Model) Query(ctx context.Context, call QueryCall, env Env) (*QueryOutcome, error) {
	return m.mach.Query(ctx, call, env)
}

// Migrate runs the manual migration name (RFC §32): each unit of work goes
// to commit; now is the migration time.
func (m *Model) Migrate(ctx context.Context, name string, env Env, now time.Time, commit func(*Outcome) error) error {
	return m.mach.Migrate(ctx, name, env, now, commit)
}

// Fold rebuilds the state of entity t with identifier id from its events
// (in the arena src) into the arena a.
func (m *Model) Fold(ctx context.Context, a, src *Arena, t TypeRef, id Value, events []Event) (Record, error) {
	return m.mach.Fold(ctx, a, src, t, id, events)
}

// Eval evaluates the interface function name (a screen condition, a
// computed argument) with arguments args in the arena a.
func (m *Model) Eval(ctx context.Context, name string, args []Value, a *Arena, caller Caller, now time.Time) (Value, error) {
	return m.mach.Eval(ctx, name, args, a, caller, now)
}

// UI is the interface program of the model (RFC §22): apps, screens,
// primitives, texts.
func (m *Model) UI() *UI {
	m.uiOnce.Do(func() {
		if m.ui == nil {
			m.ui = uigen.Generate(m.pm.Info)
		}
	})
	return m.ui
}

// ScenarioKind is the kind of a scenario.
type ScenarioKind uint8

const (
	ScenarioTest ScenarioKind = iota // an acceptance test (*.test.rr)
	ScenarioDemo                     // a demo scenario (demo "Name" in *.demo.rr, RFC §27.5)
	ScenarioPerf                     // a performance test (*.perf.rr, RFC §27.6)
)

// Scenario is a test, a demo or a performance scenario of the model.
type Scenario struct {
	Name string
	Kind ScenarioKind
	// File is the path of its file as the module was loaded; Line and End
	// are its first and last lines.
	File      string
	Line, End int
	// Lesson is the title of a test marked @lesson (compiler plan 0045);
	// Hints are its steps' ## texts by their lines in File: a driver finds
	// a step's by StepOf.
	Lesson string
	Hints  map[int]string
	// Translated are the hints in the app's other languages by language:
	// the ## lines that start with [de] are the German text of the step
	// above them (the instructions' voice-over and subtitles).
	Translated map[string]map[int]string
	// Required is a base test marked @required: no extension excludes it
	// (plan 0068).
	Required bool
	// Excluded is the extension's exclusion of this base test; nil when
	// the test is not excluded. An excluded test runs only in a model built
	// to compare (Options.Compare).
	Excluded *Exclusion
	// Pending is the reason of a test marked @pending("…"): it is checked
	// but runs only when asked for (reasonrd test --pending); "" — a test
	// that runs.
	Pending string
}

// Exclusion is an extension's exclusion of a base test: its reason, the
// extension and where it excludes it (plan 0068).
type Exclusion struct {
	Reason    string
	Extension string
	File      string
	Line      int
}

// HasSources reports whether the model was built from its sources; a
// model read from a model file has none (plan 0068: a run shows a failed
// test's scenario in words, not its code).
func (m *Model) HasSources() bool { return m.pm != nil }

// Words are the steps of the test name in words by their lines — what
// reasonr scenarios says of them, in the base language (plan 0057, T4):
// the manual driver's checklist shows them, and a run of a model file shows
// a failed test's (plan 0068). nil — no such test. A model file keeps them.
func (m *Model) Words(name string) map[int]string {
	if m.pm == nil && m.words == nil {
		return nil
	}
	m.wordsOnce.Do(func() {
		if m.pm == nil || m.pm.Info == nil {
			return // a model file's are its own
		}
		scs, _ := tools.Scenarios(m.pm.Program, m.pm.Info, m.UI(), "")
		m.words = map[string]map[int]string{}
		for _, sc := range scs {
			by := map[int]string{}
			for _, st := range sc.Steps {
				if _, ok := by[st.Line]; !ok {
					by[st.Line] = cmp.Or(st.Said, st.Word) + " " + st.Text
				}
			}
			m.words[sc.Name] = by
		}
	})
	if w, ok := m.words[name]; ok {
		return w
	}
	return m.words[strings.Trim(name, `"`)]
}

// splitHint parts a step's ## text into its text and its translations:
// a line "[de] …" begins the German one, which goes on to the next such
// line.
func splitHint(text string) (string, map[string]string) {
	var base []string
	by := map[string][]string{}
	lang := ""
	for _, l := range strings.Split(text, "\n") {
		if len(l) > 5 && l[0] == '[' && l[3] == ']' && l[4] == ' ' {
			lang, l = l[1:3], l[5:]
		}
		if lang == "" {
			base = append(base, l)
		} else {
			by[lang] = append(by[lang], l)
		}
	}
	out := map[string]string{}
	for l, lines := range by {
		out[l] = strings.Join(lines, "\n")
	}
	return strings.Join(base, "\n"), out
}

// Course is a course of lessons: its name, its role, its lessons' titles
// in order (plan 0045).
type Course struct {
	Name    string
	Role    string
	Lessons []string
}

// Courses are the model's courses in declaration order.
func (m *Model) Courses() []Course { return slices.Clone(m.courses) }

// Scenarios are the model's scenarios in declaration order. A production
// model has none.
func (m *Model) Scenarios() []Scenario { return slices.Clone(m.scenarios) }

// Tests are the names of the program's runnable tests (acceptance, demo and
// performance) in declaration order.
func (m *Model) Tests() []string { return m.mach.Tests() }

// RunScenario runs the test name on the driver d. error means there is no
// such test (ErrNotFound); failures and runtime faults are in the result.
func (m *Model) RunScenario(ctx context.Context, name string, d Driver, o TestOptions) (*TestResult, error) {
	return m.mach.RunTestWith(ctx, name, d, o)
}

// CoverBranches starts counting the arms of the model's branches the tests
// take (reasonrd test --coverage branches, plan 0049): RunScenario marks
// them, Branches.Untaken lists the arms none took.
func (m *Model) CoverBranches() *Branches { return m.mach.CoverBranches() }

// EnableUsage starts recording which parts of the program run (plan 0051,
// G6) and returns the bits; a second call returns the same. Besides the
// program's units it counts the enumeration values written and the apps'
// screens and places (plan 0057, T3), which the app API marks with
// UsedScreen and UsedPlace.
func (m *Model) EnableUsage() *Usage {
	if u := m.mach.Usage(); u != nil {
		return u
	}
	var extra []UsageUnit
	ui := m.UI()
	for i := range ui.Apps {
		a := &ui.Apps[i]
		if a.Module != "" {
			continue // its own module's tests and usage
		}
		for _, sc := range a.Screens {
			extra = append(extra, UsageUnit{Name: a.Name + "." + sc, Kind: "screen"})
		}
		for _, p := range a.Places {
			extra = append(extra, UsageUnit{Name: p.Name, Kind: "place"})
		}
	}
	return m.mach.EnableUsage(extra...)
}

// UsedScreen marks a screen of an app opened; nothing when the usage is
// not recorded.
func (m *Model) UsedScreen(app, screen string) {
	if u := m.mach.Usage(); u != nil {
		u.Used(app + "." + screen)
	}
}

// UsedPlace marks the place of an app at a screen's node used (screen ""
// is the app's root); param is the command parameter of the node's
// primitive a call went through, "" for the node's own binding (plan
// 0067). Nothing when the usage is not recorded or the node is no place.
func (m *Model) UsedPlace(app, screen string, node int, param ...string) {
	u := m.mach.Usage()
	if u == nil {
		return
	}
	want := ""
	if len(param) > 0 {
		want = param[0]
	}
	if a := m.UI().App(app); a != nil {
		for _, p := range a.Places {
			if p.Screen == screen && p.Node == node && p.Param == want {
				u.Used(p.Name)
				return
			}
		}
	}
}

// SetDebugger sets the debugger the model's runs stop for at lines (plan
// 0051, G5); nil removes it.
func (m *Model) SetDebugger(d Debugger) { m.mach.SetDebugger(d) }

// Execution is how a model's program runs (compiler plan 0055): on the
// interpreter (the reference and the default), on its compiled code linked
// into the binary (reasonr build --go, reasonr-build --compiled), or on
// both with their results compared.
type Execution = vm.Execution

const (
	Interpreted  = vm.Interpreted
	Compiled     = vm.Compiled
	Differential = vm.Differential
)

// ParseExecution reads an execution by its name: interpreted, compiled,
// differential.
func ParseExecution(s string) (Execution, error) {
	for _, e := range []Execution{Interpreted, Compiled, Differential} {
		if e.String() == s {
			return e, nil
		}
	}
	return Interpreted, fmt.Errorf("no execution %q: interpreted, compiled or differential", s)
}

// HasCompiled reports whether the program's compiled code is linked into
// this binary.
func (m *Model) HasCompiled() bool { return m.mach.HasCompiled() }

// Execution returns how the model's program runs.
func (m *Model) Execution() Execution { return m.mach.Execution() }

// SetExecution sets how the model's program runs: Compiled and
// Differential need its compiled code linked in; a model file written with
// --go runs only Compiled.
func (m *Model) SetExecution(e Execution) error { return m.mach.SetExecution(e) }

// Files maps the paths of the model's files relative to the module (as
// test failures name them) to their paths as the module was loaded.
func (m *Model) Files() map[string]string { return maps.Clone(m.files) }

// SourceHash is the hash of the model sources: the file paths and texts.
func (m *Model) SourceHash() string { return m.hash }

// PerfChecks are the source texts of the then checks of the performance
// test name, in order.
func (m *Model) PerfChecks(name string) []string { return slices.Clone(m.perf[name]) }

// PerfCheck evaluates the check i of the performance test name: stat
// returns a statistics field by its key ("cur|method|field" or
// "base|method|field"). A check that reads the baseline exists only in its
// baseline form: without baseline it is ErrNotFound.
func (m *Model) PerfCheck(ctx context.Context, name string, i int, baseline bool, stat func(key string) (Value, error)) (bool, error) {
	return m.mach.PerfCheck(ctx, lower.PerfCheck(name, i, baseline), stat)
}

// Compatible checks that the model reads the data stored with the schema
// prev (RFC §32): nil, or the errors (E11xx) that need a manual migration.
//
// A model read from a model file has no sources: its errors have no places.
func (m *Model) Compatible(prev *Schema) *Errors {
	if m.pm == nil {
		diags := compat.CheckSchema(prev, m.bc.Schema)
		if !diag.HasErrors(diags) {
			return nil
		}
		return render(source.NewFileSet(), diags)
	}
	diags := compat.Check(prev, m.pm.Program, m.pm.Info)
	if !diag.HasErrors(diags) {
		return nil
	}
	return render(m.pm.Module.FileSet, diags)
}

// CompatibleStopped is Compatible for a migration with every process of
// the previous release stopped: no rollout runs the two releases side by
// side, so a two-step change (E1109: a renamed field, a field that became
// or stopped being sensitive) is made at once — the migration renames the
// column, encrypts or decrypts the values and rebuilds the blind indexes.
func (m *Model) CompatibleStopped(prev *Schema) *Errors {
	var diags []*diag.Diagnostic
	if m.pm == nil {
		diags = compat.CheckSchema(prev, m.bc.Schema)
	} else {
		diags = compat.Check(prev, m.pm.Program, m.pm.Info)
	}
	diags = slices.DeleteFunc(diags, func(d *diag.Diagnostic) bool { return d.Spec == diag.E1109 })
	if !diag.HasErrors(diags) {
		return nil
	}
	if m.pm == nil {
		return render(source.NewFileSet(), diags)
	}
	return render(m.pm.Module.FileSet, diags)
}

// CommandReads are the projections read by the functions that run in
// commands (commands, event application, rules, methods, reactions):
// projection name → the first such function. Queries read projections
// freely.
func (m *Model) CommandReads() map[string]string {
	p := m.bc
	out := map[string]string{}
	for i := range p.Funcs {
		f := &p.Funcs[i]
		switch f.Kind {
		case bytecode.FuncCommand, bytecode.FuncApply, bytecode.FuncRule, bytecode.FuncMethod, bytecode.FuncReaction:
		default:
			continue
		}
		for pc := 0; pc < len(f.Code); {
			in, ok := bytecode.DecodeInstr(f.Code, pc)
			if !ok {
				break
			}
			pc += in.Size
			if in.Op != bytecode.OpRecLoad && in.Op != bytecode.OpRefExists {
				continue
			}
			if ti := p.Schema.Type(TypeRef(in.C)); ti != nil && ti.Kind == TypeProjection {
				if _, seen := out[ti.Name]; !seen {
					out[ti.Name] = f.Name
				}
			}
		}
	}
	return out
}

// PrimitiveUse is a primitive an app of a platform draws.
type PrimitiveUse struct {
	Name string
	// Std: the standard catalog declares it (std/ui.rr).
	Std bool
	// Apps are the apps that draw it, in name order: a runtime build may
	// give an app a catalog of its own.
	Apps []string
}

// Primitives are the primitives the apps of platform draw (their nodes and
// screens), in name order.
func (m *Model) Primitives(platform string) []PrimitiveUse {
	ui := m.UI()
	std := map[string]bool{}
	for _, p := range ui.Primitives {
		if p.Std {
			std[p.Name] = true
		}
	}
	seen := map[string]map[string]bool{} // primitive → apps
	var walk func(app string, nodes []UINode)
	walk = func(app string, nodes []UINode) {
		for _, n := range nodes {
			if n.Primitive != "" {
				if seen[n.Primitive] == nil {
					seen[n.Primitive] = map[string]bool{}
				}
				seen[n.Primitive][app] = true
			}
			walk(app, n.Children)
		}
	}
	for _, app := range ui.Apps {
		if !slices.Contains(app.Platforms, platform) {
			continue
		}
		walk(app.Name, app.Nodes)
		for _, s := range app.Screens {
			if sc := ui.Screen(s); sc != nil {
				walk(app.Name, sc.Nodes)
			}
		}
	}
	out := make([]PrimitiveUse, 0, len(seen))
	for n, apps := range seen {
		names := make([]string, 0, len(apps))
		for a := range apps {
			names = append(names, a)
		}
		sort.Strings(names)
		out = append(out, PrimitiveUse{Name: n, Std: std[n], Apps: names})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ImpactReport is the test impact analysis of a change (RFC §27.4).
type ImpactReport = pipeline.ImpactReport

// Impact analyzes the change of the module in dir against the git
// revision ref: which tests of each model it affects.
func Impact(dir, ref string) (*ImpactReport, error) { return pipeline.Impact(dir, ref, nil) }

// ImpactNodes are the nodes of the test impact analysis graph each test
// reaches (RFC §27.4): test name → nodes ("func command Ordering.Order.place").
func (m *Model) ImpactNodes() (map[string][]string, error) {
	if m.pm == nil {
		return nil, errors.New("a model from a model file has no sources")
	}
	return pipeline.Graph(m.pm).Tests, nil
}

// Mutate calls fn with each mutant of the model: the model with one
// function broken (its entry loops until the iteration limit) and the
// analysis node of that function. It checks the test impact analysis: a
// test a mutant fails must reach the broken node.
func (m *Model) Mutate(fn func(node string, mutant *Model) error) error {
	if m.pm == nil {
		return errors.New("a model from a model file has no sources")
	}
	base := pipeline.IR(m.pm)
	for i, f := range base.Funcs {
		switch f.Kind {
		case ir.FuncTest, ir.FuncMigration, ir.FuncUI:
			continue
		}
		prog := pipeline.IR(m.pm)
		broken := prog.Funcs[i]
		broken.Blocks = append([]*ir.Block{{Instrs: []ir.Instr{
			{Op: ir.OpLoopGuard, Dst: ir.NoSlot},
			{Op: ir.OpJmp, Dst: ir.NoSlot, Targets: []int{0}},
		}}}, broken.Blocks[1:]...)
		bc, err := pipeline.BuildIR(m.pm, prog)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		mach, err := vm.New(bc, vm.DefaultLimits)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		mut := &Model{pm: m.pm, bc: bc, mach: mach, ext: m.ext, test: m.test,
			scenarios: m.scenarios, perf: m.perf, files: m.files, hash: m.hash}
		if err := fn("func "+f.Kind.String()+" "+f.Name, mut); err != nil {
			return err
		}
	}
	return nil
}

// ProgramHash is the hash of the program the interpreter runs: two
// processes run the same model when their hashes are equal.
func (m *Model) ProgramHash() string {
	m.hashOnce.Do(func() {
		h := sha256.New()
		if b, err := bytecode.Encode(m.bc); err == nil {
			h.Write(b)
		}
		m.progHash = hex.EncodeToString(h.Sum(nil)[:16])
	})
	return m.progHash
}
