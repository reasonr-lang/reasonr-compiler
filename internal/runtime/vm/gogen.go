package vm

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// A program compiled to Go (compiler plan 0055, §6a) is the interpreter
// specialized: for each function, a Go function whose body is the cases of
// exec for its instructions in order — their operands constants, a jump a
// goto to its label. The cases are read from exec.go itself, so an
// instruction's compiled code is its case's code and the two cannot drift.
// The generated files are of this package (they need its run, its
// registers and its helpers): reasonr-build adds them to its build.

//go:embed exec.go
var execSource []byte

// ExecHash is the hash of the instruction cases: a compiled program runs
// only on the VM whose exec.go it was generated from.
func ExecHash() string {
	sum := sha256.Sum256(execSource)
	return hex.EncodeToString(sum[:16])
}

// cases are the parts of exec a compiled function is made of, as source
// text: the operands are the placeholders opA, opB, opC, opOp, opSize.
type cases struct {
	prologue string   // before the loop, without the test's resumption
	vars     []string // the variables the prologue declares
	head     string   // in the loop before the switch (the debugger's line)
	tail     string   // after the switch, without pc = next
	of       map[bytecode.Op]*caseText
	dflt     *caseText
}

// caseText is an instruction case: its body, and whether it jumps (sets
// next, always to the address B).
type caseText struct {
	body  string
	jumps bool
}

const (
	opA, opB, opC, opOp, opSize = "ᐸAᐳ", "ᐸBᐳ", "ᐸCᐳ", "ᐸOpᐳ", "ᐸSizeᐳ"
)

var (
	casesOnce sync.Once
	theCases  *cases
	casesErr  error
)

func execCases() (*cases, error) {
	casesOnce.Do(func() { theCases, casesErr = readCases() })
	return theCases, casesErr
}

func readCases() (*cases, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "exec.go", execSource, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var exec *ast.FuncDecl
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "exec" && fd.Recv != nil {
			exec = fd
		}
	}
	if exec == nil {
		return nil, fmt.Errorf("exec.go: no exec")
	}
	text := func(nodes ...ast.Node) string {
		var b bytes.Buffer
		for _, n := range nodes {
			placeholders(n)
			if err := printer.Fprint(&b, fset, n); err != nil {
				panic(err)
			}
			b.WriteByte('\n')
		}
		return b.String()
	}
	c := &cases{of: map[bytecode.Op]*caseText{}}
	var loop *ast.ForStmt
	var prologue []ast.Node
	for _, s := range exec.Body.List {
		if f, ok := s.(*ast.ForStmt); ok {
			loop = f
			break
		}
		if mentions(s, "start") {
			continue // the test's resumption: tests are not compiled
		}
		prologue = append(prologue, s)
		c.vars = append(c.vars, declared(s)...)
	}
	if loop == nil {
		return nil, fmt.Errorf("exec.go: exec has no loop")
	}
	c.prologue = text(prologue...)
	var sw *ast.SwitchStmt
	var head, tail []ast.Node
	for _, s := range loop.Body.List {
		switch s := s.(type) {
		case *ast.SwitchStmt:
			sw = s
			continue
		case *ast.AssignStmt:
			if id, ok := s.Lhs[0].(*ast.Ident); ok && (id.Name == "in" || id.Name == "next" || id.Name == "pc") {
				continue // the instruction, its next address and the step: the compiled code has them as constants
			}
		case *ast.DeclStmt:
			if mentions(s, "err") {
				continue
			}
		}
		if sw == nil {
			head = append(head, s)
		} else {
			tail = append(tail, s)
		}
	}
	if sw == nil {
		return nil, fmt.Errorf("exec.go: the loop has no switch")
	}
	c.head, c.tail = text(head...), text(tail...)
	for _, s := range sw.Body.List {
		cc := s.(*ast.CaseClause)
		jumps, err := jumpsTo(cc)
		if err != nil {
			return nil, err
		}
		ct := &caseText{body: text(stmts(cc.Body)...), jumps: jumps}
		if cc.List == nil {
			c.dflt = ct
			continue
		}
		for _, e := range cc.List {
			sel, ok := e.(*ast.SelectorExpr)
			if !ok {
				return nil, fmt.Errorf("exec.go: a case of %T", e)
			}
			op, ok := bytecode.Ident(sel.Sel.Name)
			if !ok {
				return nil, fmt.Errorf("exec.go: unknown operation %s", sel.Sel.Name)
			}
			c.of[op] = ct
		}
	}
	if c.dflt == nil {
		return nil, fmt.Errorf("exec.go: the switch has no default")
	}
	return c, nil
}

func stmts(list []ast.Stmt) []ast.Node {
	out := make([]ast.Node, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// placeholders replaces the instruction's operands in n (in.A …) by their
// placeholders.
func placeholders(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		for _, slot := range exprSlots(n) {
			sel, ok := (*slot).(*ast.SelectorExpr)
			if !ok {
				continue
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "in" {
				name := map[string]string{"A": opA, "B": opB, "C": opC, "Op": opOp, "Size": opSize}[sel.Sel.Name]
				if name == "" {
					panic("exec.go: in." + sel.Sel.Name)
				}
				*slot = ast.NewIdent(name)
			}
		}
		return true
	})
}

// exprSlots are the places of n's direct subexpressions.
func exprSlots(n ast.Node) []*ast.Expr {
	var out []*ast.Expr
	add := func(es ...*ast.Expr) { out = append(out, es...) }
	list := func(es []ast.Expr) {
		for i := range es {
			add(&es[i])
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		list(n.Lhs)
		list(n.Rhs)
	case *ast.BinaryExpr:
		add(&n.X, &n.Y)
	case *ast.UnaryExpr:
		add(&n.X)
	case *ast.CallExpr:
		add(&n.Fun)
		list(n.Args)
	case *ast.IndexExpr:
		add(&n.X, &n.Index)
	case *ast.SliceExpr:
		add(&n.X)
		for _, e := range []*ast.Expr{&n.Low, &n.High, &n.Max} {
			if *e != nil {
				add(e)
			}
		}
	case *ast.SelectorExpr:
		add(&n.X)
	case *ast.ParenExpr:
		add(&n.X)
	case *ast.StarExpr:
		add(&n.X)
	case *ast.KeyValueExpr:
		add(&n.Key, &n.Value)
	case *ast.CompositeLit:
		list(n.Elts)
	case *ast.ReturnStmt:
		list(n.Results)
	case *ast.ExprStmt:
		add(&n.X)
	case *ast.IfStmt:
		add(&n.Cond)
	case *ast.SwitchStmt:
		if n.Tag != nil {
			add(&n.Tag)
		}
	case *ast.CaseClause:
		list(n.List)
	case *ast.RangeStmt:
		add(&n.X)
	case *ast.ValueSpec:
		list(n.Values)
	case *ast.IncDecStmt:
		add(&n.X)
	case *ast.TypeAssertExpr:
		add(&n.X)
	}
	return out
}

// mentions reports whether n uses identifier name.
func mentions(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}

// declared are the variables statement s declares.
func declared(s ast.Stmt) []string {
	var out []string
	switch s := s.(type) {
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			for _, e := range s.Lhs {
				out = append(out, e.(*ast.Ident).Name)
			}
		}
	case *ast.DeclStmt:
		for _, sp := range s.Decl.(*ast.GenDecl).Specs {
			if vs, ok := sp.(*ast.ValueSpec); ok {
				for _, id := range vs.Names {
					out = append(out, id.Name)
				}
			}
		}
	}
	return out
}

// jumpsTo reports whether a case sets next, and checks it sets it only to
// the address B and leaves the loop only by return: a compiled case's
// jump is a goto to B's label.
func jumpsTo(cc *ast.CaseClause) (bool, error) {
	jumps := false
	var err error
	var walk func(n ast.Node, loops int) bool
	walk = func(n ast.Node, loops int) bool {
		switch n := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			ast.Inspect(n, func(m ast.Node) bool {
				if m == n {
					return true
				}
				return walk(m, loops+1)
			})
			return false
		case *ast.BranchStmt:
			if n.Tok == token.CONTINUE && loops == 0 || n.Tok == token.GOTO || n.Label != nil {
				err = fmt.Errorf("exec.go: %s in a case", n.Tok)
			}
		case *ast.AssignStmt:
			if id, ok := n.Lhs[0].(*ast.Ident); ok && id.Name == "next" {
				jumps = true
				if call, ok := n.Rhs[0].(*ast.CallExpr); !ok || len(call.Args) != 1 || !isOperand(call.Args[0], "B") {
					err = fmt.Errorf("exec.go: next set to other than B")
				}
			}
		}
		return true
	}
	for _, s := range cc.Body {
		ast.Inspect(s, func(n ast.Node) bool { return walk(n, 0) })
	}
	return jumps, err
}

func isOperand(e ast.Expr, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "in"
}

// Compilable reports whether function f is compiled: tests are not (they
// resume at their when step and stay with the interpreter).
func Compilable(f *bytecode.Func) bool { return f.Kind != bytecode.FuncTest }

// GoOptions are the options of GenerateGo.
type GoOptions struct {
	// Prefix starts the generated names, distinct for each program linked
	// into one binary ("c1a2b3c4").
	Prefix string
	// FuncsPerFile is how many functions a file holds (0 — 2,000): the Go
	// compiler builds the files of a package in parallel.
	FuncsPerFile int
}

// GenerateGo writes program p as Go files of this package: a function per
// compilable function, registered by the program's hash (StrippedHash) at
// init. The files are keyed by their names.
func GenerateGo(p *bytecode.Program, o GoOptions) (map[string][]byte, error) {
	c, err := execCases()
	if err != nil {
		return nil, err
	}
	hash := StrippedHash(p)
	if o.Prefix == "" {
		o.Prefix = "c" + hash[:8]
	}
	per := o.FuncsPerFile
	if per <= 0 {
		per = 2000
	}
	files := map[string][]byte{}
	for from := 0; from < len(p.Funcs); from += per {
		to := min(len(p.Funcs), from+per)
		var b strings.Builder
		fmt.Fprintf(&b, "// Code generated by reasonr build --go. DO NOT EDIT.\n\npackage vm\n\n")
		b.WriteString("import (\n\t\"errors\"\n\t\"fmt\"\n\n\t\"github.com/reasonr-lang/reasonr-compiler/internal/model\"\n\t\"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode\"\n)\n\n")
		b.WriteString("var _, _ = errors.Is, fmt.Errorf\n\n")
		fmt.Fprintf(&b, "func init() {\n\tregisterCompiled(%q, %q, %d, %d, []compiledFunc{\n", hash, ExecHash(), len(p.Funcs), from)
		for i := from; i < to; i++ {
			if Compilable(&p.Funcs[i]) {
				fmt.Fprintf(&b, "\t\t%s_%d,\n", o.Prefix, i)
			} else {
				b.WriteString("\t\tnil,\n")
			}
		}
		b.WriteString("\t})\n}\n")
		for i := from; i < to; i++ {
			if !Compilable(&p.Funcs[i]) {
				continue
			}
			if err := c.function(&b, o.Prefix, i, &p.Funcs[i]); err != nil {
				return nil, fmt.Errorf("%s: %w", p.Funcs[i].Name, err)
			}
		}
		files[fmt.Sprintf("zz_%s_%04d.go", o.Prefix, from/per)] = []byte(b.String())
	}
	return files, nil
}

// function writes the compiled function of p.Funcs[fi].
func (c *cases) function(b *strings.Builder, prefix string, fi int, f *bytecode.Func) error {
	code := decode(f.Code)
	var pcs []int
	targets := map[int]bool{}
	for pc := 0; pc < len(code); pc += max(int(code[pc].Size), 1) {
		in := code[pc]
		ct := c.of[in.Op]
		if ct == nil {
			ct = c.dflt
		}
		if in.Op >= bytecode.OpTestCmd && in.Op <= bytecode.OpTestRelease {
			return fmt.Errorf("a test step outside a test")
		}
		if ct.jumps && int(in.B) != pc+int(in.Size) {
			targets[int(in.B)] = true
		}
		pcs = append(pcs, pc)
	}
	fmt.Fprintf(b, "\nfunc %s_%d(r *run, f *bytecode.Func, fi int32, base int, fr *frame) (model.Value, error) {\n", prefix, fi)
	b.WriteString(c.prologue)
	b.WriteString("var next int\nvar err error\n")
	for _, v := range c.vars {
		fmt.Fprintf(b, "_ = %s\n", v)
	}
	b.WriteString("_, _ = next, err\n")
	for _, pc := range pcs {
		in := code[pc]
		ct := c.of[in.Op]
		if ct == nil {
			ct = c.dflt
		}
		size := int(in.Size)
		if targets[pc] {
			fmt.Fprintf(b, "l%d:\n", pc)
		}
		fmt.Fprintf(b, "{\nconst pc = %d\n", pc)
		rep := strings.NewReplacer(
			opA, "uint32("+strconv.FormatUint(uint64(in.A), 10)+")",
			opB, "uint32("+strconv.FormatUint(uint64(in.B), 10)+")",
			opC, "uint32("+strconv.FormatUint(uint64(in.C), 10)+")",
			opOp, "bytecode.Op("+strconv.Itoa(int(in.Op))+")",
			opSize, "uint8("+strconv.Itoa(size)+")",
		)
		b.WriteString(rep.Replace(c.head))
		fmt.Fprintf(b, "next, err = %d, nil\n", pc+size)
		b.WriteString("switch {\ndefault:\n")
		b.WriteString(rep.Replace(ct.body))
		b.WriteString("}\n")
		b.WriteString(rep.Replace(c.tail))
		if ct.jumps && targets[int(in.B)] {
			fmt.Fprintf(b, "if next == %d {\ngoto l%d\n}\n", in.B, in.B)
		}
		b.WriteString("}\n")
	}
	b.WriteString("panic(\"vm: compiled code ran past its end\")\n}\n")
	return nil
}

// StrippedHash is the hash a compiled program is registered by: of the
// program without the code of its compilable functions (Strip), so the
// program a compiled binary carries stripped has the hash of its source.
func StrippedHash(p *bytecode.Program) string {
	s := Strip(p)
	b, err := bytecode.Encode(s)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

// Strip returns p without the code of its compilable functions: what a
// compiled binary needs of a program beside its machine code (the schema,
// the sites, the positions). The interpreter cannot run it; the VM runs it
// only with its compiled code linked in.
func Strip(p *bytecode.Program) *bytecode.Program {
	s := &bytecode.Program{Schema: p.Schema, Files: p.Files, Consts: p.Consts, Reactions: p.Reactions}
	s.Funcs = slices.Clone(p.Funcs)
	for i := range s.Funcs {
		if Compilable(&s.Funcs[i]) {
			s.Funcs[i].Code = nil
		}
	}
	return s
}

// Stripped reports whether p's compilable functions have no code: a
// program for its compiled binary.
func Stripped(p *bytecode.Program) bool {
	for i := range p.Funcs {
		if Compilable(&p.Funcs[i]) {
			return len(p.Funcs[i].Code) == 0
		}
	}
	return false
}
