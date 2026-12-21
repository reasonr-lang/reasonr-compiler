package schemagen

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/counters"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// blindWrites marks the counters of a type (plan 0032), inferred with no
// syntax (package counters): a commutative event's fields, and a blind
// write — a command that only raises commutative events of its type from
// its parameters, so it reads nothing.
func blindWrites(d *types.Decl, t *model.TypeInfo) {
	if !counters.Of(d) {
		return
	}
	events := counters.Events(d)
	refs := func(fields []string) []model.FieldRef {
		var out []model.FieldRef
		for _, f := range fields {
			if fi := t.Field(f); fi != nil {
				out = append(out, fi.Ref)
			}
		}
		return out
	}
	for i := range t.Methods {
		mi := &t.Methods[i]
		m := d.Method(mi.Name)
		if m == nil {
			continue
		}
		switch mi.Kind {
		case model.MethodEvent:
			if fields, ok := events[mi.Name]; ok {
				mi.Increments = refs(fields)
			}
		case model.MethodCommand:
			if c, ok := m.Node.(*ast.CommandDecl); ok {
				fields, blind := counters.Blind(c, events)
				mi.Increments, mi.Blind = refs(fields), blind
			}
		}
	}
}
