package vm

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// The debugger's hook (plan 0051, G5): with a Debugger set, a run calls it
// before the first instruction of each line of the model it runs — a
// test's steps, a command's body, a reaction, an event's apply — and the
// debugger may block there until the person goes on. Without one a
// function pays a nil check per instruction.

// Debugger stops a run at lines.
type Debugger interface {
	Line(f *DebugFrame)
}

// DebugFrame is where a run is: the function, its source line, how deep
// in the calls, and its variables, formatted when asked.
type DebugFrame struct {
	Func   string
	File   string
	Line   int
	Depth  int
	Locals func() []DebugVar
}

// DebugVar is a variable and its value as text.
type DebugVar struct{ Name, Value string }

type debugger struct{ d Debugger }

// SetDebugger sets the debugger every run of the machine stops for; nil
// removes it.
func (m *Machine) SetDebugger(d Debugger) {
	if d == nil {
		m.debug.Store(nil)
		return
	}
	m.debug.Store(&debugger{d})
}

// debugLine calls the debugger when the run reaches a new line.
func (r *run) debugLine(d *debugger, f *bytecode.Func, pc int, last *int, regs []model.Value, self model.Value) {
	file, line := r.m.prog.Position(f, pc)
	if line <= 0 || line == *last {
		return
	}
	*last = line
	a := r.a
	d.d.Line(&DebugFrame{Func: f.Name, File: file, Line: line, Depth: r.depth, Locals: func() []DebugVar {
		var out []DebugVar
		for i, name := range f.RegNames {
			if name != "" && i < len(regs) && name[0] != '_' {
				out = append(out, DebugVar{Name: name, Value: a.Format(regs[i])})
			}
		}
		if self.Kind == model.KindRecord {
			if ti := r.m.schema.Type(self.Type); ti != nil {
				fields := a.Elems(self)
				for i := range ti.Fields {
					if i < len(fields) {
						out = append(out, DebugVar{Name: ti.Fields[i].Name, Value: a.Format(fields[i])})
					}
				}
			}
		}
		return out
	}})
}
