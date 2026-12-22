package module

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
)

// UX patterns and page templates (compiler plan 0060): a pattern is a named
// layout with parameters used as a layout line, a template a whole screen
// with slots (screen Rides = ListPage(Ride.Board, card: RidePage)). Both
// are expanded here, before the checks: a screen that uses one is replaced
// in Decls by a copy with the lines expanded, so the checks, the UI program
// and the runtimes see primitives only; the files keep what was written.

// The kinds of a pattern's parameters.
const (
	patQuery   = "query"   // Type.Method of a query: a node's binding
	patCommand = "command" // Type.Method or [target].Method of a command
	patScreen  = "screen"  // a screen: a binding, onOpen: and the like
	patField   = "field"   // a field of the rows: a field line
	patText    = "text"    // a string: a label
	patValue   = "value"   // any expression: a property's value
)

var patternKinds = []string{patQuery, patCommand, patScreen, patField, patText, patValue}

var (
	textPatternKind   = "parameter %s: no kind %q; the kinds are query, command, screen, field, text and value"
	textPatternArg    = "%s has no parameter %s"
	textPatternMiss   = "%s needs its parameter %s (%s)"
	textPatternAs     = "%s's parameter %s is a %s: %s"
	textPatternLoop   = "%s uses itself (%s): a pattern expands to primitives"
	textPatternTwice  = "%s is declared twice"
	textTemplateLine  = "%s is a page template: a screen is made by it, screen X = %s(…)"
	textPatternScreen = "%s is a pattern, a layout line: a screen is made by a template"
	textSlotNone      = "%s has no slot %s"
	textSlotOutside   = "slot %s outside a template: a slot is a template's, or a screen's lines for its template's"
	textSlotLine      = "a screen made by a template holds only the slots it fills: slot Name"
	textPatternUnused = "%s %s is used nowhere"
)

var wantKind = map[string]string{
	patQuery:   "a query, Type.Method",
	patCommand: "a command, Type.Method or [target].Method",
	patScreen:  "a screen's name",
	patField:   "a field's name",
	patText:    `a text, "…"`,
	patValue:   "a value",
}

type patterns struct {
	p    *Program
	bag  *diag.Bag
	by   map[string]*ast.PatternDecl
	used map[*ast.PatternDecl]bool
}

// expandPatterns expands the patterns and templates of the model and of the
// standard library and takes their declarations out of Decls.
func (p *Program) expandPatterns(bag *diag.Bag) {
	ps := &patterns{p: p, bag: bag, by: map[string]*ast.PatternDecl{}, used: map[*ast.PatternDecl]bool{}}
	for _, d := range p.Std {
		if pd, ok := d.(*ast.PatternDecl); ok {
			ps.by[pd.Name.Name] = pd
			ps.used[pd] = true // the library's: none is unused
		}
	}
	keep := p.Decls[:0:0]
	var own []*ast.PatternDecl
	for _, d := range p.Decls {
		pd, ok := d.(*ast.PatternDecl)
		if !ok {
			keep = append(keep, d)
			continue
		}
		if prev := ps.by[pd.Name.Name]; prev != nil && !ps.used[prev] {
			bag.Add(diag.E0717, rangeOf(pd.Name), fmt.Sprintf(textPatternTwice, pd.Name.Name)).Note(rangeOf(prev.Name), "declared here")
			continue
		}
		ps.checkParams(pd)
		ps.by[pd.Name.Name] = pd
		own = append(own, pd)
	}
	p.Patterns = append(p.Patterns, own...)
	if len(ps.by) == 0 {
		return
	}
	p.Decls = keep
	for i, d := range p.Decls {
		switch d := d.(type) {
		case *ast.ScreenDecl:
			if d.Template == nil && !ps.uses(d.Nodes) {
				continue
			}
			cp := *d
			cp.Template = nil
			if d.Template != nil {
				cp.Nodes = ps.template(d)
			}
			cp.Nodes = ps.expand(cp.Nodes, nil)
			p.replace(i, d, &cp)
		case *ast.AppDecl:
			var nodes []ast.UINode
			for _, it := range d.Items {
				if n, ok := it.(ast.UINode); ok {
					nodes = append(nodes, n)
				}
			}
			if !ps.uses(nodes) {
				continue
			}
			cp := *d
			cp.Items = nil
			for _, it := range d.Items {
				n, ok := it.(ast.UINode)
				if !ok {
					cp.Items = append(cp.Items, it)
					continue
				}
				for _, x := range ps.expand([]ast.UINode{n}, nil) {
					if ai, ok := x.(ast.AppItem); ok {
						cp.Items = append(cp.Items, ai)
					}
				}
			}
			p.replace(i, d, &cp)
		}
	}
	for _, pd := range own {
		if !ps.used[pd] {
			what := "pattern"
			if pd.Template {
				what = "template"
			}
			bag.Add(diag.W1305, rangeOf(pd.Name), fmt.Sprintf(textPatternUnused, what, pd.Name.Name))
		}
	}
}

// replace puts the expanded copy of d in Decls, with what the program knows
// of d.
func (p *Program) replace(i int, d, cp ast.Decl) {
	p.Decls[i] = cp
	if p.origin[d] {
		p.origin[cp] = true
	}
	if p.Expanded == nil {
		p.Expanded = map[ast.Decl]ast.Decl{}
	}
	p.Expanded[cp] = d
}

func (ps *patterns) checkParams(pd *ast.PatternDecl) {
	if pd.Params == nil {
		return
	}
	for _, par := range pd.Params.List {
		if k := paramKind(par); !contains(patternKinds, k) {
			ps.bag.Add(diag.E0717, rangeOf(par.Type), fmt.Sprintf(textPatternKind, par.Name.Name, k))
		}
	}
}

func paramKind(par *ast.Param) string {
	if nt, ok := par.Type.(*ast.NamedType); ok && len(nt.Path) == 1 {
		return strings.TrimSuffix(nt.Path[0].Name, "?")
	}
	return ""
}

// optional reports whether a parameter may be left out (kind?): the lines,
// properties and arguments that use it go then.
func optional(par *ast.Param) bool {
	nt, ok := par.Type.(*ast.NamedType)
	return ok && len(nt.Path) == 1 && strings.HasSuffix(nt.Path[0].Name, "?")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// uses reports whether the lines use a pattern or hold a slot.
func (ps *patterns) uses(nodes []ast.UINode) bool {
	for _, n := range nodes {
		switch n := n.(type) {
		case *ast.PrimNode:
			if ps.by[n.Name.Name] != nil || ps.uses(n.Children) {
				return true
			}
		case *ast.FieldNode:
			if ps.uses(n.Children) {
				return true
			}
		case *ast.SlotNode:
			return true
		}
	}
	return false
}

// expand expands the pattern lines among nodes; stack are the patterns
// being expanded, against a pattern using itself.
func (ps *patterns) expand(nodes []ast.UINode, stack []*ast.PatternDecl) []ast.UINode {
	var out []ast.UINode
	for _, n := range nodes {
		switch n := n.(type) {
		case *ast.PrimNode:
			pd := ps.by[n.Name.Name]
			if pd == nil {
				if ps.uses(n.Children) {
					cp := *n
					cp.Children = ps.expand(n.Children, stack)
					n = &cp
				}
				out = append(out, n)
				continue
			}
			ps.used[pd] = true
			if pd.Template {
				ps.bag.Add(diag.E0717, rangeOf(n.Name), fmt.Sprintf(textTemplateLine, pd.Name.Name, pd.Name.Name))
				continue
			}
			if loop := indexOf(stack, pd); loop >= 0 {
				var names []string
				for _, s := range stack[loop:] {
					names = append(names, s.Name.Name)
				}
				ps.bag.Add(diag.E0718, rangeOf(n.Name), fmt.Sprintf(textPatternLoop, pd.Name.Name, strings.Join(append(names, pd.Name.Name), " → ")))
				continue
			}
			slots := map[string]*ast.SlotNode{}
			for _, c := range n.Children {
				if s, ok := c.(*ast.SlotNode); ok {
					slots[s.Name.Name] = s
				}
			}
			body, ok := ps.instance(pd, n, slots)
			if !ok {
				continue
			}
			body = ps.expand(body, append(stack, pd))
			if n.Hint != nil && len(body) > 0 {
				// The use's @hint is its first line's (compiler plan 0059).
				switch first := body[0].(type) {
				case *ast.PrimNode:
					if first.Hint == nil {
						first.Hint = n.Hint
					}
				case *ast.FieldNode:
					if first.Hint == nil {
						first.Hint = n.Hint
					}
				}
			}
			out = append(out, body...)
		case *ast.FieldNode:
			if ps.uses(n.Children) {
				cp := *n
				cp.Children = ps.expand(n.Children, stack)
				n = &cp
			}
			out = append(out, n)
		case *ast.SlotNode:
			ps.bag.Add(diag.E0719, rangeOf(n.Name), fmt.Sprintf(textSlotOutside, n.Name.Name))
		default:
			out = append(out, n)
		}
	}
	return out
}

func indexOf(stack []*ast.PatternDecl, pd *ast.PatternDecl) int {
	for i, s := range stack {
		if s == pd {
			return i
		}
	}
	return -1
}

// template is the layout of a screen made by a template: the template's
// lines with the screen's arguments and its slots.
func (ps *patterns) template(d *ast.ScreenDecl) []ast.UINode {
	use := d.Template
	pd := ps.by[use.Name.Name]
	switch {
	case pd == nil:
		ps.bag.Add(diag.E0717, rangeOf(use.Name), fmt.Sprintf("no page template %s", use.Name.Name))
		return nil
	case !pd.Template:
		ps.bag.Add(diag.E0717, rangeOf(use.Name), fmt.Sprintf(textPatternScreen, pd.Name.Name))
		return nil
	}
	ps.used[pd] = true
	slots := map[string]*ast.SlotNode{}
	for _, n := range d.Nodes {
		s, ok := n.(*ast.SlotNode)
		if !ok {
			ps.bag.Add(diag.E0719, rangeOf(n), textSlotLine)
			continue
		}
		slots[s.Name.Name] = s
	}
	body, _ := ps.instance(pd, use, slots)
	return body
}

// instance is a pattern's lines for one use: the arguments put in for its
// parameters, the slots filled.
func (ps *patterns) instance(pd *ast.PatternDecl, use *ast.PrimNode, slots map[string]*ast.SlotNode) ([]ast.UINode, bool) {
	var params []*ast.Param
	if pd.Params != nil {
		params = pd.Params.List
	}
	args := map[string]ast.Expr{}
	ok := true
	if use.Binding != nil {
		if len(params) == 0 {
			ps.bag.Add(diag.E0717, rangeOf(use.Binding), fmt.Sprintf("%s has no parameters", pd.Name.Name))
			ok = false
		} else {
			args[params[0].Name.Name] = bindingExpr(use.Binding)
		}
	}
	if use.Args != nil {
		for _, a := range use.Args.Args {
			if a.Name == nil {
				continue
			}
			if findParam(params, a.Name.Name) == nil {
				ps.bag.Add(diag.E0717, rangeOf(a.Name), fmt.Sprintf(textPatternArg, pd.Name.Name, a.Name.Name))
				ok = false
				continue
			}
			args[a.Name.Name] = a.Value
		}
	}
	if use.Label != nil {
		if par := findParam(params, "label"); par != nil {
			args["label"] = use.Label
		}
	}
	missing := map[string]bool{}
	for _, par := range params {
		x, has := args[par.Name.Name]
		kind := paramKind(par)
		if !has && optional(par) {
			missing[par.Name.Name] = true
			continue
		}
		if !has {
			ps.bag.Add(diag.E0717, rangeOf(use.Name), fmt.Sprintf(textPatternMiss, pd.Name.Name, par.Name.Name, wantKind[kind]))
			ok = false
			continue
		}
		if !fits(kind, x) {
			ps.bag.Add(diag.E0717, rangeOf(x), fmt.Sprintf(textPatternAs, pd.Name.Name, par.Name.Name, kind, wantKind[kind]))
			ok = false
		}
	}
	if !ok {
		return nil, false
	}
	names := map[string]bool{}
	ps.slotNames(pd.Nodes, names)
	for name, sl := range slots {
		if !names[name] {
			ps.bag.Add(diag.E0719, rangeOf(sl.Name), fmt.Sprintf(textSlotNone, pd.Name.Name, name))
		}
	}
	s := &subst{args: args, kinds: map[string]string{}, slots: slots, missing: missing}
	for _, par := range params {
		s.kinds[par.Name.Name] = paramKind(par)
	}
	var out []ast.UINode
	for _, n := range pd.Nodes {
		out = append(out, s.nodes([]ast.UINode{clone(n).(ast.UINode)})...)
	}
	return out, true
}

func (ps *patterns) slotNames(nodes []ast.UINode, names map[string]bool) {
	for _, n := range nodes {
		switch n := n.(type) {
		case *ast.SlotNode:
			names[n.Name.Name] = true
			ps.slotNames(n.Children, names)
		case *ast.PrimNode:
			ps.slotNames(n.Children, names)
		case *ast.FieldNode:
			ps.slotNames(n.Children, names)
		}
	}
}

func findParam(params []*ast.Param, name string) *ast.Param {
	for _, p := range params {
		if p.Name.Name == name {
			return p
		}
	}
	return nil
}

// bindingExpr is a use's binding as the expression it was written as.
func bindingExpr(b *ast.Binding) ast.Expr {
	var x ast.Expr
	switch {
	case b.Target != nil:
		x = &ast.SelectorExpr{X: b.Target, Dot: b.Dot, Sel: b.Method}
	case b.Method != nil:
		x = &ast.SelectorExpr{X: b.Type, Dot: b.Dot, Sel: b.Method}
	default:
		x = b.Type
	}
	if b.Args != nil {
		x = &ast.CallExpr{Fun: x, Args: b.Args}
	}
	return x
}

// fits reports whether an argument is of a parameter's kind.
func fits(kind string, x ast.Expr) bool {
	if c, ok := x.(*ast.CallExpr); ok && (kind == patQuery || kind == patCommand || kind == patScreen) {
		x = c.Fun
	}
	switch kind {
	case patQuery, patCommand:
		sel, ok := x.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if _, ok := sel.X.(*ast.Ident); ok {
			return true
		}
		_, ok = sel.X.(*ast.BracketExpr)
		return ok && kind == patCommand
	case patScreen:
		id, ok := x.(*ast.Ident)
		return ok && isUpperName(id.Name)
	case patField:
		id, ok := x.(*ast.Ident)
		return ok && !isUpperName(id.Name)
	case patText:
		lit, ok := x.(*ast.BasicLit)
		return ok && lit.Kind == token.STRING
	}
	return true
}

func isUpperName(s string) bool { return s != "" && s[0] >= 'A' && s[0] <= 'Z' }

// subst puts a use's arguments in a pattern's cloned lines.
type subst struct {
	args  map[string]ast.Expr
	kinds map[string]string
	slots map[string]*ast.SlotNode
	// missing are the optional parameters the use left out.
	missing map[string]bool
}

// gone reports whether an identifier is a left-out optional parameter.
func (s *subst) gone(id *ast.Ident) bool { return id != nil && s.missing[id.Name] }

// holder reports whether a pattern's line holds only slots: once they are
// empty, it goes too (an Actions part with nothing in it).
func holder(children []ast.UINode) bool {
	if len(children) == 0 {
		return false
	}
	for _, c := range children {
		if _, ok := c.(*ast.SlotNode); !ok {
			return false
		}
	}
	return true
}

func (s *subst) arg(name string) (ast.Expr, bool) {
	x, ok := s.args[name]
	if !ok {
		return nil, false
	}
	return clone(x).(ast.Expr), true
}

func (s *subst) nodes(nodes []ast.UINode) []ast.UINode {
	var out []ast.UINode
	for _, n := range nodes {
		switch n := n.(type) {
		case *ast.SlotNode:
			if sl, filled := s.slots[n.Name.Name]; filled {
				for _, l := range sl.Children {
					out = append(out, clone(l).(ast.UINode)) // the user's lines: not the pattern's parameters
				}
				continue
			}
			out = append(out, s.nodes(n.Children)...) // the slot's own lines by default
		case *ast.PrimNode:
			if b := n.Binding; b != nil && b.Target == nil && b.Method == nil && s.gone(b.Type) {
				continue // bound to a parameter left out
			}
			slotsOnly := holder(n.Children)
			s.prim(n)
			if slotsOnly && len(n.Children) == 0 {
				continue
			}
			out = append(out, n)
		case *ast.FieldNode:
			if s.gone(n.Name) {
				continue
			}
			if x, ok := s.arg(n.Name.Name); ok && s.kinds[n.Name.Name] == patScreen {
				// A screen parameter as a line: the screen, embedded or a
				// navigation item, with the line's label and condition.
				if c, ok := x.(*ast.CallExpr); ok {
					x = c.Fun
				}
				if id, ok := x.(*ast.Ident); ok {
					pn := &ast.PrimNode{Name: id, Label: n.Label, IfPos: n.IfPos, Cond: s.expr(n.Cond), Rparen: n.Rparen, EndPos: n.EndPos}
					pn.Children = s.nodes(n.Children)
					out = append(out, pn)
					continue
				}
			}
			if x, ok := s.arg(n.Name.Name); ok && s.kinds[n.Name.Name] == patField {
				if id, ok := x.(*ast.Ident); ok {
					n.Name = id
				}
			}
			n.PrimArgs = s.argList(n.PrimArgs)
			n.Cond = s.expr(n.Cond)
			n.Children = s.nodes(n.Children)
			out = append(out, n)
		case *ast.OnNode:
			if s.gone(n.Screen) {
				continue
			}
			if n.Screen != nil {
				if x, ok := s.arg(n.Screen.Name); ok {
					if c, ok := x.(*ast.CallExpr); ok {
						x, n.Args = c.Fun, c.Args
					}
					if id, ok := x.(*ast.Ident); ok {
						n.Screen = id
					}
				}
			}
			n.Args = s.argList(n.Args)
			out = append(out, n)
		default:
			out = append(out, n)
		}
	}
	return out
}

func (s *subst) prim(n *ast.PrimNode) {
	if b := n.Binding; b != nil {
		if b.Target == nil && b.Method == nil {
			if x, ok := s.arg(b.Type.Name); ok {
				if nb := toBinding(x); nb != nil {
					if b.Args != nil && nb.Args == nil {
						nb.Args = s.argList(b.Args)
					}
					n.Binding = nb
					b = nil
				}
			}
		}
		if b != nil {
			b.Args = s.argList(b.Args)
			if b.Target != nil {
				b.Target = s.expr(b.Target).(*ast.BracketExpr)
			}
		}
	}
	if n.Args != nil {
		var rest []*ast.Arg
		for _, a := range n.Args.Args {
			if id, ok := a.Value.(*ast.Ident); ok && s.gone(id) {
				continue
			}
			a.Value = s.expr(a.Value)
			if lit, ok := a.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING && a.Name != nil && a.Name.Name == "label" {
				n.Label = lit
				continue
			}
			rest = append(rest, a)
		}
		n.Args.Args = rest
		if len(rest) == 0 {
			n.Args = nil
		}
	}
	n.Cond = s.expr(n.Cond)
	n.Children = s.nodes(n.Children)
}

// toBinding turns an argument into a node's binding: Type.Method(args),
// [target].Method(args) or Screen(args).
func toBinding(x ast.Expr) *ast.Binding {
	b := &ast.Binding{}
	if c, ok := x.(*ast.CallExpr); ok {
		b.Args, x = c.Args, c.Fun
	}
	switch x := x.(type) {
	case *ast.Ident:
		b.Type = x
		return b
	case *ast.SelectorExpr:
		b.Dot, b.Method = x.Dot, x.Sel
		switch t := x.X.(type) {
		case *ast.Ident:
			b.Type = t
			return b
		case *ast.BracketExpr:
			b.Target = t
			return b
		}
	}
	return nil
}

func (s *subst) argList(l *ast.ArgList) *ast.ArgList {
	if l == nil {
		return nil
	}
	for _, a := range l.Args {
		a.Value = s.expr(a.Value)
	}
	return l
}

// expr puts the arguments in for the parameters' names in an expression.
func (s *subst) expr(x ast.Expr) ast.Expr {
	if x == nil {
		return nil
	}
	if id, ok := x.(*ast.Ident); ok {
		if v, ok := s.arg(id.Name); ok {
			return v
		}
		return id
	}
	v := reflect.ValueOf(x)
	s.walk(v)
	return x
}

// walk replaces the parameters' identifiers inside a cloned expression;
// a selector's name and a call's named arguments' names are not values.
func (s *subst) walk(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if sel, ok := v.Interface().(*ast.SelectorExpr); ok {
			sel.X = s.expr(sel.X)
			return
		}
		if a, ok := v.Interface().(*ast.Arg); ok {
			a.Value = s.expr(a.Value)
			return
		}
		s.walk(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			if f.Kind() == reflect.Interface && !f.IsNil() {
				if e, ok := f.Interface().(ast.Expr); ok {
					f.Set(reflect.ValueOf(s.expr(e)))
					continue
				}
			}
			s.walk(f)
		}
	case reflect.Slice:
		for i := range v.Len() {
			e := v.Index(i)
			if e.Kind() == reflect.Interface && !e.IsNil() {
				if x, ok := e.Interface().(ast.Expr); ok {
					e.Set(reflect.ValueOf(s.expr(x)))
					continue
				}
			}
			s.walk(e)
		}
	}
}

// clone is a deep copy of a node: the checks keep what they learn by node,
// so each use of a pattern has nodes of its own.
func clone(n any) any {
	return deepCopy(reflect.ValueOf(n)).Interface()
}

func deepCopy(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		if _, ok := v.Interface().(*ast.CommentGroup); ok {
			return v // documentation is shared: nothing keeps it by node
		}
		cp := reflect.New(v.Elem().Type())
		cp.Elem().Set(deepCopy(v.Elem()))
		return cp
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		cp := reflect.New(v.Type()).Elem()
		cp.Set(deepCopy(v.Elem()))
		return cp
	case reflect.Struct:
		cp := reflect.New(v.Type()).Elem()
		for i := range v.NumField() {
			if cp.Field(i).CanSet() {
				cp.Field(i).Set(deepCopy(v.Field(i)))
			}
		}
		return cp
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		cp := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			cp.Index(i).Set(deepCopy(v.Index(i)))
		}
		return cp
	}
	return v
}
