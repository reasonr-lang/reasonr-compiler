package vm

import (
	"sort"
	"strings"
	"sync/atomic"

	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// Branches counts the arms of a program's branches (reasonrd test
// --coverage branches, plan 0049, T5): every conditional jump of the model's
// code — an if and its else, a match's arms, a loop entered and skipped,
// the right side of && and || — marked when it jumps and when it falls
// through; an arm no test took is named by the line it goes on to.
// The tests running on the machine mark them; Untaken lists the arms none
// took. A test's own code and the code the compiler generates are not
// counted.
type Branches struct {
	prog  *bytecode.Program
	index map[*bytecode.Func][]int32 // a function's branch number by address; -1 — none
	list  []branchAt
	marks []atomic.Uint32 // bit 0: jumped, bit 1: fell through
}

type branchAt struct {
	f             *bytecode.Func
	pc            int
	jump, through int // the addresses its arms go on to
}

// Arm is an arm no test took: from the condition at Line the code never
// went on to the line To (0 — the function's end, or a line of its own).
type Arm struct {
	File string
	Line int
	To   int
	Func string // the method: Order.Place
}

// CoverBranches starts counting the branches of the model's code and
// returns their counts; a second call returns the same.
func (m *Machine) CoverBranches() *Branches {
	if b := m.cover.Load(); b != nil {
		return b
	}
	b := m.newBranches()
	if !m.cover.CompareAndSwap(nil, b) {
		return m.cover.Load()
	}
	return b
}

// newBranches is the table of the model's branches, none marked.
func (m *Machine) newBranches() *Branches {
	b := &Branches{prog: m.prog, index: map[*bytecode.Func][]int32{}}
	for i := range m.prog.Funcs {
		f := &m.prog.Funcs[i]
		if f.Kind == bytecode.FuncTest || f.Kind == bytecode.FuncUI || strings.Contains(f.Name, "._") {
			continue // a test's code, a layout's, the compiler's (_fanout…)
		}
		code := m.code[i]
		var at []int32
		for pc := range code {
			in := &code[pc]
			if in.Op != bytecode.OpBrTrue && in.Op != bytecode.OpBrFalse && in.Op != bytecode.OpBrNone && in.Op != bytecode.OpBrSome {
				continue
			}
			if file, _ := m.prog.Position(f, pc); file == "" {
				continue
			}
			if at == nil {
				at = make([]int32, len(code))
				for j := range at {
					at[j] = -1
				}
			}
			at[pc] = int32(len(b.list))
			b.list = append(b.list, branchAt{f: f, pc: pc, jump: int(in.B), through: pc + int(in.Size)})
		}
		if at != nil {
			b.index[f] = at
		}
	}
	b.marks = make([]atomic.Uint32, len(b.list))
	return b
}

// mark marks the arm a branch took.
func (b *Branches) mark(f *bytecode.Func, pc int, jumped bool) {
	at := b.index[f]
	if pc >= len(at) || at[pc] < 0 {
		return
	}
	bit := uint32(2)
	if jumped {
		bit = 1
	}
	m := &b.marks[at[pc]]
	if m.Load()&bit == 0 {
		m.Or(bit)
	}
}

// Untaken are the arms no test took, by file and line.
func (b *Branches) Untaken() []Arm {
	var out []Arm
	for i, br := range b.list {
		got := b.marks[i].Load()
		file, line := b.prog.Position(br.f, br.pc)
		for _, jumped := range []bool{true, false} {
			bit := uint32(2)
			if jumped {
				bit = 1
			}
			if got&bit != 0 {
				continue
			}
			to := br.through
			if jumped {
				to = br.jump
			}
			_, toLine := b.prog.Position(br.f, to)
			out = append(out, Arm{File: file, Line: line, To: toLine, Func: br.f.Name})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out
}

// Reset forgets the arms taken: a run of the tests counts its own.
func (b *Branches) Reset() {
	for i := range b.marks {
		b.marks[i].Store(0)
	}
}

// Total is the number of arms counted.
func (b *Branches) Total() int { return 2 * len(b.list) }

// TotalOf is the number of arms counted in the functions keep keeps (by
// name, Order.Place): a product's own, without a module's it requires.
func (b *Branches) TotalOf(keep func(fn string) bool) int {
	n := 0
	for _, br := range b.list {
		if keep(br.f.Name) {
			n += 2
		}
	}
	return n
}
