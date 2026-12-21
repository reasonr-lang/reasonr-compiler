package vm

import (
	"fmt"
	"sync"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// compiledFunc is a function of a program compiled to Go (gogen.go): it
// runs like exec over the same frame.
type compiledFunc = func(r *run, f *bytecode.Func, fi int32, base int, fr *frame) (model.Value, error)

// Execution is how a machine runs its program's functions (compiler plan
// 0055).
type Execution int32

const (
	// Interpreted: the interpreter runs every function — the reference
	// and the default.
	Interpreted Execution = iota
	// Compiled: the program's compiled code, linked into the binary, runs
	// its functions; tests stay with the interpreter.
	Compiled
	// Differential: every call from outside runs on both and their
	// results are compared; a difference is the call's fault. The
	// interpreter's result is the call's.
	Differential
)

func (e Execution) String() string {
	switch e {
	case Compiled:
		return "compiled"
	case Differential:
		return "differential"
	}
	return "interpreted"
}

// compiledProgram is a program compiled into this binary.
type compiledProgram struct {
	exec  string // the hash of exec.go it was generated from
	funcs []compiledFunc
}

var (
	compiledMu       sync.Mutex
	compiledPrograms = map[string]*compiledProgram{} // by StrippedHash
)

// registerCompiled is called by a generated file's init: funcs are the
// program's functions from number from on, of n in all. Only generated
// files call it.
//
//deadcode:keep the generated files of reasonr build --compiled call it
func registerCompiled(hash, exec string, n, from int, funcs []compiledFunc) {
	compiledMu.Lock()
	defer compiledMu.Unlock()
	c := compiledPrograms[hash]
	if c == nil {
		c = &compiledProgram{exec: exec, funcs: make([]compiledFunc, n)}
		compiledPrograms[hash] = c
	}
	copy(c.funcs[from:], funcs)
}

var _ = registerCompiled

// compiledFor returns the compiled code of p linked into the binary; nil
// when there is none.
func compiledFor(p *bytecode.Program) ([]compiledFunc, error) {
	compiledMu.Lock()
	any := len(compiledPrograms) > 0
	compiledMu.Unlock()
	if !any {
		return nil, nil
	}
	hash := StrippedHash(p)
	compiledMu.Lock()
	c := compiledPrograms[hash]
	compiledMu.Unlock()
	if c == nil {
		return nil, nil
	}
	if c.exec != ExecHash() {
		return nil, fmt.Errorf("vm: program %s was compiled for another interpreter (%s, this one is %s)", hash, c.exec, ExecHash())
	}
	return c.funcs, nil
}

// HasCompiled reports whether the program's compiled code is linked in.
func (m *Machine) HasCompiled() bool { return m.compiled != nil }

// Execution returns how the machine runs its program.
func (m *Machine) Execution() Execution { return Execution(m.execution.Load()) }

// SetExecution sets how the machine runs its program. Compiled and
// Differential need the program's compiled code linked in; a stripped
// program runs only compiled.
func (m *Machine) SetExecution(e Execution) error {
	switch {
	case e != Interpreted && m.compiled == nil:
		return fmt.Errorf("vm: the program's compiled code is not linked into this binary (reasonr build --go, reasonr-build --compiled)")
	case e != Compiled && m.stripped:
		return fmt.Errorf("vm: the program is compiled: it carries no code for the interpreter")
	}
	m.execution.Store(int32(e))
	return nil
}
