package vm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/tycheg/reasonr-compiler/internal/model"
	"github.com/tycheg/reasonr-compiler/internal/runtime/bytecode"
)

// Usage records which parts of the program ran (plan 0051, G6): a bit per
// unit — a command, a query, a reaction, a rule, an event's apply, an
// event emitted, an error raised, each arm of a branch — set the first time
// it runs: after that one load and one branch, no lock, no allocation. The
// engine flushes the bits and reports the units that never ran in an
// environment's window: what production does not use.
type Usage struct {
	names []UsageUnit
	bits  []atomic.Uint32 // by unit, a bit each in a word of its own
	funcs []int32         // a function's unit by its number; -1 — none
	// events and errors: their unit by type, then method; -1 — none.
	methods [][]int32
	arms    *Branches
	armUnit []int32 // a branch's first arm's unit by its number; its other arm is next
	// armAt is, by function number, the unit of the first arm of the
	// branch at each address; -1 — no branch there.
	armAt [][]int32
}

// UsageUnit is a unit of the program by a name that outlives a release:
// its declaration's qualified name, and for an arm its ordinal in the
// declaration and the hash of the declaration's code — a changed body
// starts its arms afresh.
type UsageUnit struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // command, query, on, acl, rule, apply, event, error, arm
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
}

// EnableUsage starts recording the usage bits and returns them; a second
// call returns the same.
func (m *Machine) EnableUsage() *Usage {
	if u := m.usage.Load(); u != nil {
		return u
	}
	u := &Usage{funcs: make([]int32, len(m.prog.Funcs))}
	add := func(name, kind, file string, line int) int32 {
		u.names = append(u.names, UsageUnit{Name: name, Kind: kind, File: file, Line: line})
		return int32(len(u.names) - 1)
	}
	for i := range m.prog.Funcs {
		u.funcs[i] = -1
		f := &m.prog.Funcs[i]
		switch f.Kind {
		case bytecode.FuncCommand, bytecode.FuncQuery, bytecode.FuncReaction, bytecode.FuncACL, bytecode.FuncRule, bytecode.FuncApply:
		default:
			continue
		}
		if strings.Contains(f.Name, "._") || strings.HasPrefix(f.Name, "_") {
			continue // the compiler's code
		}
		file, line := m.prog.Position(f, 0)
		u.funcs[i] = add(f.Name, f.Kind.String(), file, line)
	}
	u.methods = make([][]int32, len(m.schema.Types)+1)
	for ti := range m.schema.Types {
		t := &m.schema.Types[ti]
		row := make([]int32, len(t.Methods))
		for j := range t.Methods {
			row[j] = -1
			mi := &t.Methods[j]
			if mi.Generated || strings.HasPrefix(mi.Name, "_") || t.Module != "" {
				continue
			}
			switch mi.Kind {
			case model.MethodEvent:
				row[j] = add(t.Name+"."+mi.Name, "event", "", 0)
			case model.MethodError:
				row[j] = add(t.Name+"."+mi.Name, "error", "", 0)
			}
		}
		if int(t.Ref) < len(u.methods) {
			u.methods[t.Ref] = row
		}
	}
	// The arms of the branches, by the counts' table of the coverage.
	b := m.newBranches()
	u.arms = b
	ordinal := map[*bytecode.Func]int{}
	for _, br := range b.list {
		n := ordinal[br.f]
		ordinal[br.f] = n + 1
		file, line := m.prog.Position(br.f, br.pc)
		h := codeHash(br.f)
		u.armUnit = append(u.armUnit, add(fmt.Sprintf("%s#%d.jump@%s", br.f.Name, n, h), "arm", file, line))
		add(fmt.Sprintf("%s#%d.through@%s", br.f.Name, n, h), "arm", file, line)
	}
	u.armAt = make([][]int32, len(m.prog.Funcs))
	for i := range m.prog.Funcs {
		at := b.index[&m.prog.Funcs[i]]
		if at == nil {
			continue
		}
		row := make([]int32, len(at))
		for pc, br := range at {
			row[pc] = -1
			if br >= 0 {
				row[pc] = u.armUnit[br]
			}
		}
		u.armAt[i] = row
	}
	u.bits = make([]atomic.Uint32, len(u.names))
	if !m.usage.CompareAndSwap(nil, u) {
		return m.usage.Load()
	}
	return u
}

// codeHash is a short hash of a function's code.
func codeHash(f *bytecode.Func) string {
	h := sha256.New()
	for _, w := range f.Code {
		h.Write([]byte{byte(w), byte(w >> 8), byte(w >> 16), byte(w >> 24)})
	}
	return hex.EncodeToString(h.Sum(nil)[:4])
}

func (u *Usage) set(i int32) {
	if i >= 0 && u.bits[i].Load() == 0 {
		u.bits[i].Store(1)
	}
}

// ranFunc marks a function that ran.
func (u *Usage) ranFunc(fi int) {
	if fi >= 0 && fi < len(u.funcs) {
		u.set(u.funcs[fi])
	}
}

// ranMethod marks an event emitted or an error raised.
func (u *Usage) ranMethod(t model.TypeRef, mr model.MethodRef) {
	if int(t) < len(u.methods) {
		if row := u.methods[t]; int(mr) < len(row) {
			u.set(row[mr])
		}
	}
}

// ranArm marks the arm a branch took: at is the function's armAt row.
func (u *Usage) ranArm(at []int32, pc int, jumped bool) {
	if pc >= len(at) || at[pc] < 0 {
		return
	}
	i := at[pc]
	if !jumped {
		i++
	}
	if u.bits[i].Load() == 0 {
		u.bits[i].Store(1)
	}
}

// Units are the program's units, in the order of the bits.
func (u *Usage) Units() []UsageUnit { return u.names }

// Bits are the units that ran since the last Take, a bit each (unit i is
// bit i%8 of byte i/8), and clears them: the engine ORs them into its store.
func (u *Usage) Take() []byte {
	out := make([]byte, (len(u.bits)+7)/8)
	for i := range u.bits {
		if u.bits[i].Load() != 0 {
			u.bits[i].Store(0)
			out[i/8] |= 1 << (i % 8)
		}
	}
	return out
}
