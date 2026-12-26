// Package link links an extension built against a package with the base's
// program (compiler plan 0068). The extension's program is lowered from the
// base's declarations, which have no bodies, and the extension's code; the
// base's program, from the package, has the bodies. The linked program is
// the one compiling the base and the extension together gives.
package link

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
)

// Options say what of the extension's program replaces the base's.
type Options struct {
	// Wraps are the base's commands an addition wraps, by function name
	// ("Hiring.Application.Reject"): the extension's function is the
	// command now, the base's body is <name>$base.
	Wraps []string
	// Rules are the rules the extension overrides, by function name.
	Rules []string
	// Excluded are the base tests the extension excludes; they stay when
	// the program compares (Compare).
	Excluded []string
	Compare  bool
}

// Program links ext, the extension's program, with base, the base's. Of a
// function both have, the base's stays — it has the body — but for a
// wrapped command, an overridden rule and the layout's functions, which
// are the extension's; a reaction of the extension gets a name of its own.
// The extension's additions to the base's lists go into the base's
// functions, and a base's command raising an event the extension reacts
// to calls the reactions.
func Program(base, ext *ir.Program, o Options) (*ir.Program, error) {
	out := &ir.Program{Extension: ext.Extension}
	out.Files = append(append([]string(nil), base.Files...), ext.Files...)
	shift := len(base.Files)
	replaced := map[string]bool{}
	for _, n := range o.Wraps {
		replaced[n] = true
	}
	for _, n := range o.Rules {
		replaced[n] = true
	}
	excluded := map[string]bool{}
	if !o.Compare {
		for _, n := range o.Excluded {
			excluded[n] = true
		}
	}
	type key struct {
		kind ir.FuncKind
		name string
	}
	have := map[key]bool{}
	for _, f := range base.Funcs {
		have[key{f.Kind, f.Name}] = true
	}
	// The extension's reactions after the base's of the same event, named
	// on: Type.on.event, Type.on.event#2, ….
	renamed := map[string]string{}
	for _, f := range ext.Funcs {
		if f.Kind != ir.FuncReaction || !have[key{f.Kind, f.Name}] {
			continue
		}
		stem, n := f.Name, 1
		if i := strings.LastIndex(stem, "#"); i > 0 {
			stem = stem[:i]
		}
		name := stem
		for have[key{f.Kind, name}] || renamed[name] != "" {
			n++
			name = stem + "#" + strconv.Itoa(n)
		}
		renamed[f.Name] = name
	}
	for _, f := range base.Funcs {
		switch {
		case f.Kind == ir.FuncUI:
			continue // the layout is the extension's
		case f.Kind == ir.FuncTest && excluded[f.Name]:
			continue
		case (f.Kind == ir.FuncCommand || f.Kind == ir.FuncRule) && replaced[f.Name]:
			continue
		}
		out.Funcs = append(out.Funcs, cloneFunc(f))
	}
	for _, f := range ext.Funcs {
		k := key{f.Kind, f.Name}
		if name, ok := renamed[f.Name]; ok && f.Kind == ir.FuncReaction {
			k.name = name
		}
		switch {
		case f.Kind == ir.FuncUI:
		case (f.Kind == ir.FuncCommand || f.Kind == ir.FuncRule) && replaced[f.Name]:
		case have[k]:
			continue // the base's has the body
		}
		cp := cloneFunc(f)
		cp.Name = k.name
		for _, b := range cp.Blocks {
			for i := range b.Instrs {
				if b.Instrs[i].File > 0 {
					b.Instrs[i].File += shift
				}
			}
		}
		out.Funcs = append(out.Funcs, cp)
	}
	// The reactions: the base's, then the extension's, by event.
	byEvent := map[string]*ir.Reaction{}
	add := func(r *ir.Reaction, rename map[string]string) {
		x := byEvent[r.Event]
		if x == nil {
			x = &ir.Reaction{Event: r.Event}
			byEvent[r.Event] = x
			out.Reactions = append(out.Reactions, x)
		}
		for _, fn := range r.Funcs {
			if n, ok := rename[fn]; ok {
				fn = n
			}
			if !slices.Contains(x.Funcs, fn) {
				x.Funcs = append(x.Funcs, fn)
			}
		}
	}
	for _, r := range base.Reactions {
		add(r, nil)
	}
	baseReacted := map[string]bool{}
	for _, r := range base.Reactions {
		baseReacted[r.Event] = true
	}
	for _, r := range ext.Reactions {
		add(r, renamed)
	}
	// A base function that raises an event the extension reacts to calls
	// the reactions before it returns, as one compiled with them does.
	reacted := map[string]bool{}
	for e := range byEvent {
		reacted[e] = true
	}
	for _, f := range out.Funcs {
		if f.Kind != ir.FuncCommand && f.Kind != ir.FuncReaction {
			continue
		}
		reactsTo(f, reacted)
	}
	for _, x := range ext.Extends {
		f := out.Func(ir.FuncQuery, x.Target)
		if f == nil {
			return nil, fmt.Errorf("link: the base has no list %s", x.Target)
		}
		if err := ir.ApplyQueryExt(f, x); err != nil {
			return nil, fmt.Errorf("link: %w", err)
		}
	}
	if err := ir.Verify(out); err != nil {
		return nil, fmt.Errorf("link: %w", err)
	}
	return out, nil
}

// reactsTo adds react before each return of f when f raises an event of
// its own type that has reactions and does not call them yet.
func reactsTo(f *ir.Func, reacted map[string]bool) {
	raises, reacts := false, false
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			switch in.Op {
			case ir.OpEvent:
				if reacted[in.Sym] && strings.HasPrefix(in.Sym, f.Owner+".") {
					raises = true
				}
			case ir.OpReact:
				reacts = true
			}
		}
	}
	if !raises || reacts {
		return
	}
	for _, b := range f.Blocks {
		var out []ir.Instr
		for _, in := range b.Instrs {
			if in.Op == ir.OpRet || in.Op == ir.OpRetVal {
				out = append(out, ir.Instr{Op: ir.OpReact, Dst: ir.NoSlot, File: in.File, Line: in.Line})
			}
			out = append(out, in)
		}
		b.Instrs = out
	}
}

// cloneFunc copies a function deeply enough to change its instructions.
func cloneFunc(f *ir.Func) *ir.Func {
	cp := *f
	cp.Slots = slices.Clone(f.Slots)
	cp.Consts = slices.Clone(f.Consts)
	cp.Blocks = make([]*ir.Block, len(f.Blocks))
	for i, b := range f.Blocks {
		nb := &ir.Block{Instrs: make([]ir.Instr, len(b.Instrs))}
		for j, in := range b.Instrs {
			in.Args = slices.Clone(in.Args)
			in.Names = slices.Clone(in.Names)
			if in.Find != nil {
				s := *in.Find
				s.Where = slices.Clone(s.Where)
				s.Sorts = slices.Clone(s.Sorts)
				in.Find = &s
			}
			nb.Instrs[j] = in
		}
		cp.Blocks[i] = nb
	}
	return &cp
}
