// Package surface is what a base model publishes to its customers'
// extensions (plan 0068): the public commands and queries with their
// parameters and rows, the events and their fields, the errors and
// notifications, the states of the machines, the declared rules, the
// screens with their slots, the roles and the feature flags. What is not in
// it is inside the base: the aggregates' fields, the private commands and
// queries, the indexes, the projections, the external systems. A customer's
// extension names only the surface (Check), so the base may change its
// inside without breaking its customers.
package surface

import (
	"slices"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Version is the version of the surface's JSON.
const Version = 1

// Surface is a base model's surface.
type Surface struct {
	Version  int      `json:"version"`
	Roles    []string `json:"roles,omitempty"`
	Features []string `json:"features,omitempty"`
	Types    []Type   `json:"types"`
	Screens  []Screen `json:"screens,omitempty"`
	Apps     []string `json:"apps,omitempty"`

	items map[string]bool // Key of every item
}

// Type is an aggregate, an actor, a value or an enum of the surface.
type Type struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // aggregate, actor, value, enum
	Doc  string `json:"doc,omitempty"`
	// ID is the identifier's kind of an aggregate or an actor: uuid,
	// sequence, string or the key's value type.
	ID string `json:"id,omitempty"`
	// Fields are a value's fields; of an aggregate or an actor only the
	// fields of its machines, whose states its commands' @when and
	// wrongState publish already.
	Fields   []Field   `json:"fields,omitempty"`
	Machines []Machine `json:"machines,omitempty"`
	Values   []string  `json:"values,omitempty"` // an enum's
	Methods  []Method  `json:"methods,omitempty"`
}

// Field is a field or a parameter: its type as the model writes it.
type Field struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Default bool   `json:"default,omitempty"`
}

// Machine is a state machine: its field and its states.
type Machine struct {
	Field  string   `json:"field"`
	States []string `json:"states"`
}

// Method is a command, a query, an event, an error, a notification, a
// rule or a value's method.
type Method struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Doc    string  `json:"doc,omitempty"`
	Access string  `json:"access,omitempty"` // the access list as written: "recruiter, admin"
	Params []Field `json:"params,omitempty"`
	Result string  `json:"result,omitempty"`
	Create bool    `json:"create,omitempty"`
	When   string  `json:"when,omitempty"` // the states of @when as written
	// Errors are the errors a command raises itself, by name, and those of
	// its machine (wrongState, wrongTransition).
	Errors []string `json:"errors,omitempty"`
	// Sorts are the orders of a query's @sorts.
	Sorts []string `json:"sorts,omitempty"`
	// Screens are the screens a command or a query is on: where a person
	// starts it (the API and MCP reach every public one).
	Screens []string `json:"screens,omitempty"`
}

// Screen is a screen or a section of the surface: its parameters, the
// slots an extension adds to and the elements it may hide, move or relabel.
type Screen struct {
	Name     string   `json:"name"`
	Section  bool     `json:"section,omitempty"`
	Exported bool     `json:"exported,omitempty"`
	Params   []Field  `json:"params,omitempty"`
	Slots    []string `json:"slots,omitempty"`
}

// Key is the name of a surface item: "Hiring.Application" (a type),
// "Hiring.Application.Reject" (a method), "Hiring.Application.stage" (a
// machine's field), "screen Hiring.ApplicationPage", "slot
// Hiring.ApplicationPage.approval", "role recruiter", "feature tips".
type Key = string

// Has reports whether item key is in the surface.
func (s *Surface) Has(key Key) bool { return s.items[key] }

// Items are the keys of every item, sorted.
func (s *Surface) Items() []Key {
	out := make([]Key, 0, len(s.items))
	for k := range s.items {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Of is the surface of the base model of p: its declarations that do not
// come from an extension.
func Of(p *module.Program, info *sema.Info) *Surface {
	b := &builder{p: p, info: info, s: &Surface{Version: Version, Types: []Type{}, items: map[string]bool{}}, types: map[*types.Decl]bool{}}
	b.build()
	return b.s
}

type builder struct {
	p     *module.Program
	info  *sema.Info
	s     *Surface
	types map[*types.Decl]bool // the value and enum types the surface names
	queue []*types.Decl
}

func (b *builder) base(n ast.Node) bool { return n != nil && !b.p.FromExtension(n) }

func (b *builder) build() {
	for name, r := range b.info.Roles {
		if b.base(r) {
			b.s.Roles = append(b.s.Roles, name)
			b.s.items["role "+name] = true
		}
	}
	sort.Strings(b.s.Roles)
	for name, f := range b.info.Features {
		if b.base(f) {
			b.s.Features = append(b.s.Features, name)
			b.s.items["feature "+name] = true
		}
	}
	sort.Strings(b.s.Features)
	onScreens := b.screens()
	for _, d := range b.info.DeclList {
		if !b.base(d.Node) || d.Owner != nil || (d.Kind != types.EntityDecl && d.Kind != types.ActorDecl) {
			continue
		}
		if e, ok := d.Node.(*ast.EntityDecl); ok && !e.IsAggregate && !e.IsActor {
			continue
		}
		b.entity(d, onScreens)
	}
	for len(b.queue) > 0 {
		d := b.queue[0]
		b.queue = b.queue[1:]
		b.value(d)
	}
	sort.Slice(b.s.Types, func(i, j int) bool { return b.s.Types[i].Name < b.s.Types[j].Name })
}

// entity adds an aggregate or an actor: its identifier, its machines'
// fields, its public commands and queries, events, errors, notifications
// and rules.
func (b *builder) entity(d *types.Decl, onScreens map[string][]string) {
	kind := "aggregate"
	if d.Kind == types.ActorDecl {
		kind = "actor"
	}
	t := Type{Name: d.Name, Kind: kind, Doc: docOf(d.Node)}
	b.s.items[d.Name] = true
	if d.ID != nil {
		t.ID = types.Unwrap(d.ID.Base).String()
		b.ref(d.ID.Base)
	}
	machined := map[string]bool{}
	for _, mi := range b.p.Machines[d.Node] {
		machined[mi.Field] = true
	}
	for _, f := range d.Fields {
		if !machined[f.Name] || !b.base(f.Node) {
			continue
		}
		t.Fields = append(t.Fields, Field{Name: f.Name, Type: f.Type.String()})
		b.s.items[d.Name+"."+f.Name] = true
		b.ref(f.Type)
		mc := Machine{Field: f.Name}
		if e, ok := types.Unwrap(f.Type).(*types.Enum); ok {
			for _, v := range e.Decl.Values {
				mc.States = append(mc.States, v.Name)
			}
		}
		t.Machines = append(t.Machines, mc)
	}
	for _, m := range d.Methods {
		if !b.base(m.Node) {
			continue
		}
		switch m.Kind {
		case types.Command, types.Query:
			if !m.Public() {
				continue
			}
		case types.Event, types.Error, types.Notification, types.Rule:
			if strings.HasPrefix(m.Name, "_") {
				continue
			}
		default:
			continue
		}
		sm := b.method(m)
		sm.Screens = onScreens[d.Name+"."+m.Name]
		if m.Kind == types.Command {
			sm.Errors = b.errorsOf(d, m)
		}
		t.Methods = append(t.Methods, sm)
		b.s.items[d.Name+"."+m.Name] = true
	}
	sortMethods(t.Methods)
	b.s.Types = append(b.s.Types, t)
}

// value adds a value or an enum a surface item names: all its fields,
// values and methods.
func (b *builder) value(d *types.Decl) {
	t := Type{Name: d.Name, Doc: docOf(d.Node)}
	switch d.Kind {
	case types.EnumDecl:
		t.Kind = "enum"
		for _, v := range d.Values {
			t.Values = append(t.Values, v.Name)
		}
	case types.ValueDecl:
		t.Kind = "value"
		for _, f := range d.Fields {
			t.Fields = append(t.Fields, Field{Name: f.Name, Type: f.Type.String()})
			b.s.items[d.Name+"."+f.Name] = true
			b.ref(f.Type)
		}
		for _, m := range d.Methods {
			if m.Kind == types.ValueMethod && b.base(m.Node) {
				t.Methods = append(t.Methods, b.method(m))
				b.s.items[d.Name+"."+m.Name] = true
			}
		}
	default:
		return
	}
	b.s.items[d.Name] = true
	b.s.Types = append(b.s.Types, t)
}

// method is a method's signature, and it adds the types it names.
func (b *builder) method(m *types.Method) Method {
	sm := Method{Name: m.Name, Kind: m.Kind.String(), Doc: docOf(m.Node)}
	for _, p := range m.Params {
		if strings.HasPrefix(p.Name, "_") {
			continue // the engine's: _prepared
		}
		f := Field{Name: p.Name, Type: p.Type.String()}
		if prm, ok := p.Node.(*ast.Param); ok && prm.Default != nil {
			f.Default = true
		}
		sm.Params = append(sm.Params, f)
		b.ref(p.Type)
	}
	if m.Result != nil {
		if _, void := m.Result.(*types.Void); !void {
			sm.Result = m.Result.String()
			b.ref(m.Result)
		}
	}
	switch n := m.Node.(type) {
	case *ast.CommandDecl:
		sm.Access = accessText(n.Access)
		sm.Create = n.Create.IsValid()
		if n.When != nil {
			sm.When = argsText(n.When)
		}
	case *ast.QueryDecl:
		sm.Access = accessText(n.Access)
		if n.Sorts != nil {
			for _, o := range n.Sorts.Sorts {
				sm.Sorts = append(sm.Sorts, o.Name.Name)
			}
		}
	}
	return sm
}

// errorsOf are the errors a command raises in its body and those of its
// machine's checks.
func (b *builder) errorsOf(d *types.Decl, m *types.Method) []string {
	var out []string
	if c, ok := m.Node.(*ast.CommandDecl); ok {
		if c.Body != nil {
			ast.Inspect(c.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if k := b.info.Calls[call]; k != nil && k.Kind == sema.CallMethod && k.Method.Kind == types.Error {
						out = append(out, k.Method.Name)
					}
				}
				return true
			})
		}
		if c.When != nil {
			out = append(out, "wrongState")
		}
	}
	if len(b.p.Machines[d.Node]) > 0 {
		out = append(out, "wrongTransition")
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// ref adds the value and enum types t names.
func (b *builder) ref(t types.Type) {
	switch t := t.(type) {
	case *types.Optional:
		b.ref(t.Elem)
	case *types.List:
		b.ref(t.Elem)
	case *types.Set:
		b.ref(t.Elem)
	case *types.Map:
		b.ref(t.Key)
		b.ref(t.Elem)
	case *types.Page:
		b.ref(t.Elem)
	case *types.Stream:
		b.ref(t.Elem)
	case *types.Value:
		b.add(t.Decl)
	case *types.Enum:
		b.add(t.Decl)
	}
}

func (b *builder) add(d *types.Decl) {
	if d == nil || b.types[d] || !b.base(d.Node) {
		return
	}
	b.types[d] = true
	b.queue = append(b.queue, d)
}

// screens adds the base's screens and sections with their slots, and
// returns the screens each method is on.
func (b *builder) screens() map[string][]string {
	on := map[string][]string{}
	for _, d := range b.info.DeclList {
		if !b.base(d.Node) || (d.Kind != types.ScreenDecl && d.Kind != types.SectionDecl) {
			continue
		}
		sc := Screen{Name: d.Name, Section: d.Kind == types.SectionDecl}
		var nodes []ast.UINode
		switch n := d.Node.(type) {
		case *ast.ScreenDecl:
			sc.Exported = n.Exported.IsValid()
			nodes = n.Nodes
			if n.Template != nil {
				// A template's slots the screen fills are its slots too.
				for _, x := range n.Nodes {
					if s, ok := x.(*ast.SlotNode); ok {
						sc.Slots = append(sc.Slots, s.Name.Name)
					}
				}
			}
		case *ast.SectionDecl:
			sc.Exported = n.Exported.IsValid()
		}
		for _, p := range d.Params {
			sc.Params = append(sc.Params, Field{Name: p.Name, Type: p.Type.String()})
		}
		for _, n := range nodes {
			ast.Inspect(n, func(n ast.Node) bool {
				pn, ok := n.(*ast.PrimNode)
				if !ok {
					return true
				}
				if slot := SlotOf(pn); slot != "" {
					sc.Slots = append(sc.Slots, slot)
				}
				if pn.Binding != nil && pn.Binding.Method != nil && pn.Binding.Type != nil {
					// The method a line calls or reads, by its type's full name.
					if td := b.typeNamed(d.Context, pn.Binding.Type.Name); td != nil {
						key := td.Name + "." + pn.Binding.Method.Name
						on[key] = append(on[key], d.Name)
					}
				}
				return true
			})
		}
		sort.Strings(sc.Slots)
		sc.Slots = slices.Compact(sc.Slots)
		b.s.items["screen "+d.Name] = true
		for _, s := range sc.Slots {
			b.s.items["slot "+d.Name+"."+s] = true
		}
		b.s.Screens = append(b.s.Screens, sc)
	}
	for _, d := range b.info.DeclList {
		if b.base(d.Node) && d.Kind == types.AppDecl {
			b.s.Apps = append(b.s.Apps, d.Name)
			b.s.items["app "+d.Name] = true
		}
	}
	sort.Slice(b.s.Screens, func(i, j int) bool { return b.s.Screens[i].Name < b.s.Screens[j].Name })
	sort.Strings(b.s.Apps)
	for k, v := range on {
		sort.Strings(v)
		on[k] = slices.Compact(v)
	}
	return on
}

// typeNamed is the declaration a layout names by its short name in its
// bounded context, or by its full name.
func (b *builder) typeNamed(context, name string) *types.Decl {
	if context != "" {
		if d := b.info.Decls[context+"."+name]; d != nil {
			return d
		}
	}
	return b.info.Decls[name]
}

// docOf is a declaration's or a member's ## text.
func docOf(n ast.Node) string {
	var g *ast.CommentGroup
	switch n := n.(type) {
	case *ast.EntityDecl:
		g = n.Doc
	case *ast.ValueDecl:
		g = n.Doc
	case *ast.EnumDecl:
		g = n.Doc
	case *ast.CommandDecl:
		g = n.Doc
	case *ast.QueryDecl:
		g = n.Doc
	case *ast.EventDecl:
		g = n.Doc
	case *ast.ErrorDecl:
		g = n.Doc
	case *ast.NotificationDecl:
		g = n.Doc
	case *ast.RuleDecl:
		g = n.Doc
	case *ast.MethodDecl:
		g = n.Doc
	}
	return strings.TrimSpace(g.Text())
}

// accessText is an access list as written: "recruiter, admin".
func accessText(l *ast.AccessList) string {
	if l == nil {
		return ""
	}
	var names []string
	for _, n := range l.Names {
		names = append(names, n.Name)
	}
	return strings.Join(names, ", ")
}

// argsText is an annotation's identifier arguments as written: @when(a, b)
// is "a, b"; a named one is "field: [a, b]".
func argsText(a *ast.Annotation) string {
	if a.Args == nil {
		return ""
	}
	var out []string
	for _, x := range a.Args.Args {
		out = append(out, exprText(x.Value))
	}
	return strings.Join(out, ", ")
}

func exprText(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.BracketExpr:
		var xs []string
		for _, x := range e.Elems {
			xs = append(xs, exprText(x))
		}
		return "[" + strings.Join(xs, ", ") + "]"
	}
	return "…"
}

// SlotOf is the slot a layout line names: Actions(slot: approval) is slot
// approval; "" when it names none.
func SlotOf(n *ast.PrimNode) string {
	if n.Args == nil {
		return ""
	}
	for _, a := range n.Args.Args {
		if a.Name != nil && a.Name.Name == "slot" {
			if id, ok := a.Value.(*ast.Ident); ok {
				return id.Name
			}
		}
	}
	return ""
}

func sortMethods(ms []Method) {
	order := map[string]int{"command": 0, "query": 1, "event": 2, "error": 3, "notification": 4, "rule": 5, "method": 6}
	sort.SliceStable(ms, func(i, j int) bool {
		if order[ms[i].Kind] != order[ms[j].Kind] {
			return order[ms[i].Kind] < order[ms[j].Kind]
		}
		return ms[i].Name < ms[j].Name
	})
}
