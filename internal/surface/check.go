package surface

import (
	"reflect"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// The advice of E1014 by what the extension names.
var (
	adviceField   = "a customer's extension reads the base's data through its public queries and the fields of its events, and keeps its own in fields of its own"
	adviceCommand = "call a public command (%s), or add a check to one with in %s(…)"
	adviceQuery   = "call a public query (%s), or add a filter to one with in %s(…)"
	adviceEvent   = "an extension reacts to the base's events with on; it raises events of its own"
	adviceType    = "it is not in the base's surface (reasonr surface): use the types its public commands and queries name"
	adviceSystem  = "the base's integrations are its own: declare an external system of the extension"
	adviceProj    = "a projection is the base's own: declare a projection of the extension"
	adviceIndex   = "an index is the base's own: the compiler builds the one a list of the extension needs"
	adviceSlot    = "the base names the slots an extension adds lines to (%s): ask the owner for one"
	adviceAccess  = "an access by the base's field reads that field: give the command a role or an actor type"
)

// Check reports, for a customer's extension (trust(customer)), every name
// of the extension's code that is inside the base: not in s, the base's
// surface (E1014).
func Check(p *module.Program, info *sema.Info, s *Surface) []*diag.Diagnostic {
	c := &checker{p: p, info: info, s: s, seen: map[source.Pos]bool{}}
	for _, f := range p.Files {
		if !strings.HasPrefix(f.Rel, module.ExtensionsDir+"/") {
			continue
		}
		for _, d := range f.AST.Decls {
			c.decl(d)
		}
	}
	diag.Sort(c.bag.List())
	return c.bag.List()
}

type checker struct {
	p    *module.Program
	info *sema.Info
	s    *Surface
	bag  diag.Bag
	seen map[source.Pos]bool
	used map[string]bool // the surface items the extension names
}

// has reports whether item key is in the surface, and records its use.
func (c *checker) has(key string) bool {
	if !c.s.Has(key) {
		return false
	}
	if c.used != nil {
		c.used[key] = true
	}
	return true
}

// Used are the surface items a customer's extension names, sorted: what its
// contract says it uses (plan 0068).
func Used(p *module.Program, info *sema.Info, s *Surface) []string {
	c := &checker{p: p, info: info, s: s, seen: map[source.Pos]bool{}, used: map[string]bool{}}
	for _, f := range p.Files {
		if strings.HasPrefix(f.Rel, module.ExtensionsDir+"/") {
			for _, d := range f.AST.Decls {
				c.decl(d)
			}
		}
	}
	out := make([]string, 0, len(c.used))
	for k := range c.used {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// base reports whether a declaration or a member is the base's.
func (c *checker) base(n ast.Node) bool { return n != nil && !c.p.FromExtension(n) }

func (c *checker) report(n ast.Node, what, advice string) {
	if c.seen[n.Pos()] {
		return
	}
	c.seen[n.Pos()] = true
	c.bag.Add(diag.E1014, source.Range{Start: n.Pos(), End: n.End()}, what, advice)
}

func (c *checker) decl(d ast.Decl) {
	switch d := d.(type) {
	case *ast.ACLDecl:
		for _, m := range d.Members {
			if on, ok := m.(*ast.OnDecl); ok && c.info.On[on] != nil {
				c.has(c.info.On[on].Model.Name + "." + on.Event.Name)
			}
		}
	case *ast.ExtendDecl:
		if d.IsScreen() {
			screen := c.screenName(d)
			for _, in := range d.Ins {
				if screen != "" && !c.has("slot "+screen+"."+in.Part.Name) {
					c.report(in.Part, "part "+in.Part.Name+" of screen "+screen, sprintf(adviceSlot, c.slots(screen)))
				}
			}
		} else if td := c.typeNamed(d, d.Name.Name); td != nil && c.base(td.Node) {
			switch {
			case td.Kind == types.ScreenDecl:
				if !c.has("screen " + td.Name) {
					c.report(d.Name, "screen "+td.Name, adviceType)
				}
			case !c.has(td.Name):
				c.report(d.Name, td.Name, adviceType)
			}
		}
		td := c.typeNamed(d, d.Name.Name)
		for _, m := range d.Members {
			switch m := m.(type) {
			case *ast.IndexDecl:
				c.index(d, m)
			case *ast.OnDecl:
				if td != nil && len(m.Path) == 0 {
					c.has(td.Name + "." + m.Event.Name)
				}
			case *ast.RuleDecl:
				if td != nil {
					c.has(td.Name + "." + m.Name.Name)
				}
			case *ast.InDecl:
				if td != nil {
					c.has(td.Name + "." + m.Name.Name)
				}
			}
		}
	}
	ast.Inspect(d, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			c.ident(n)
		case *ast.SelectorExpr:
			c.selector(n)
		case *ast.CallExpr:
			c.call(n)
		case *ast.TestCall:
			if a, ok := c.info.TestAs[n]; ok && a.Kind == sema.AccessRole && a.Role != nil {
				c.has("role " + c.info.RoleNames[a.Role])
			}
		case *ast.AccessList:
			for _, id := range n.Names {
				if a, ok := c.info.Access[id]; ok && a.Kind == sema.AccessRole && a.Role != nil {
					c.has("role " + c.info.RoleNames[a.Role])
				}
			}
			for _, id := range n.Names {
				if a, ok := c.info.Access[id]; ok && a.Kind == sema.AccessField && a.Field != nil && c.base(a.Field.Node) {
					if owner := c.info.Owner[a.Field.Node.(*ast.FieldDecl)]; owner != nil && !c.has(owner.Name+"."+a.Field.Name) {
						c.report(id, "field "+owner.Name+"."+a.Field.Name, adviceAccess)
					}
				}
			}
		}
		if te, ok := n.(ast.TypeExpr); ok {
			c.typeExpr(te)
		}
		if ti, ok := n.(ast.ThenItem); ok {
			// A test's expected notification or error is the base's.
			if m := c.info.Then[ti]; m != nil {
				if owner := c.info.Owner[m.Node]; owner != nil {
					c.has(owner.Name + "." + m.Name)
				}
			}
		}
		return true
	})
}

// ident checks a name that resolves to a field or an enum value.
func (c *checker) ident(id *ast.Ident) {
	o := c.info.Uses[id]
	if o == nil {
		return
	}
	switch o.Kind {
	case sema.ObjField:
		v := o.Var
		if v == nil {
			v = &types.Var{Name: o.Name, Node: o.Node}
		}
		c.field(id, v)
	case sema.ObjEnumValue:
		if o.Enum != nil && c.base(o.Enum.Node) && !c.has(o.Enum.Name) {
			c.report(id, o.Enum.Name, adviceType)
		}
	}
}

// field checks a field of a base type the extension reads.
func (c *checker) field(n ast.Node, v *types.Var) {
	fd, ok := v.Node.(*ast.FieldDecl)
	if !ok || fd == nil || !c.base(fd) {
		return
	}
	owner := c.info.Owner[fd]
	if owner == nil || c.has(owner.Name+"."+v.Name) {
		return
	}
	if fd.Was != nil && fd.Was.Name == c.p.Extension+"."+v.Name {
		c.report(n, "field "+owner.Name+"."+v.Name, "the base took it from the extension (@was("+fd.Was.Name+")) and its values are the base's now: drop the extension's field and its writes, and read it through a public query")
		return
	}
	c.report(n, "field "+owner.Name+"."+v.Name, adviceField)
}

// selector checks x.field of a base entity's record.
func (c *checker) selector(x *ast.SelectorExpr) {
	if r, ok := types.Unwrap(c.info.Types[x.X]).(*types.Record); ok && r.Owner != nil {
		if f := r.Owner.Field(x.Sel.Name); f != nil {
			c.field(x.Sel, f)
		}
	}
}

// call checks a call of a base method or type.
func (c *checker) call(x *ast.CallExpr) {
	if ix := c.info.TextMatches[x]; ix != nil && ix.Node != nil && c.base(ix.Node) {
		c.report(x, "index "+ix.Name, adviceIndex)
	}
	k := c.info.Calls[x]
	if k == nil {
		return
	}
	if k.Method != nil && c.base(k.Method.Node) && k.Decl != nil {
		name := k.Decl.Name + "." + k.Method.Name
		if k.Method.Kind == types.Query && c.s.Has(name) {
			// The rows it gives are the extension's to read.
			if v, ok := types.Unwrap(rowType(k.Method.Result)).(*types.Value); ok {
				c.has(v.Decl.Name)
			}
		}
		switch {
		case k.Kind == sema.CallRequest:
			c.report(x.Fun, "request "+name, adviceSystem)
		case k.Method.Kind == types.Event:
			c.report(x.Fun, "event "+name, adviceEvent)
		case (k.Method.Kind == types.Command || k.Method.Kind == types.Query) && !c.has(name):
			format, what := adviceCommand, "command "
			if k.Method.Kind == types.Query {
				format, what = adviceQuery, "query "
			}
			via := c.publicCallers(k.Decl, k.Method)
			first := publicName(k.Method.Name)
			list := "one that reaches it"
			if len(via) > 0 {
				first, list = via[0], strings.Join(via, ", ")+" reach it"
			}
			c.report(x.Fun, what+name, strings.Replace(strings.Replace(format, "%s", list, 1), "%s", first, 1))
		case !c.has(name):
			c.report(x.Fun, name, adviceType)
		}
		return
	}
	if k.Decl == nil || !c.base(k.Decl.Node) {
		return
	}
	switch k.Kind {
	case sema.CallUpsert:
		c.report(x.Fun, "projection "+k.Decl.Name, adviceProj)
	case sema.CallConstruct, sema.CallConvert, sema.CallIDParse:
		if !c.has(k.Decl.Name) {
			c.report(x.Fun, k.Decl.Name, adviceType)
		}
	}
}

// typeExpr checks a type the extension writes.
func (c *checker) typeExpr(te ast.TypeExpr) {
	t := c.info.TypeExprs[te]
	var d *types.Decl
	switch t := types.Unwrap(t).(type) {
	case *types.Value:
		d = t.Decl
	case *types.Enum:
		d = t.Decl
	case *types.ID:
		d = t.Owner
	case *types.Record:
		d = t.Owner
	}
	if d == nil || !c.base(d.Node) || c.has(d.Name) {
		return
	}
	what, advice := d.Name, adviceType
	switch d.Kind {
	case types.ProjectionDecl:
		what, advice = "projection "+d.Name, adviceProj
	case types.ExternalDecl:
		what, advice = "external system "+d.Name, adviceSystem
	}
	c.report(te, what, advice)
}

// index checks the keys of an index an extension declares on a base type.
func (c *checker) index(d *ast.ExtendDecl, ix *ast.IndexDecl) {
	td := c.typeNamed(d, d.Name.Name)
	if td == nil {
		return
	}
	for _, k := range ix.Keys {
		if k.Path == nil || len(k.Path.Elems) == 0 {
			continue
		}
		id := k.Path.Elems[0]
		if f := td.Field(id.Name); f != nil {
			c.field(id, f)
		}
	}
}

// typeNamed is the declaration name in the bounded context of n.
func (c *checker) typeNamed(n ast.Node, name string) *types.Decl {
	if cx := c.p.Context(n); cx != "" {
		if d := c.info.Decls[cx+"."+name]; d != nil {
			return d
		}
	}
	return c.info.Decls[name]
}

// screenName is the full name of the screen an extension extends.
func (c *checker) screenName(d *ast.ExtendDecl) string {
	if td := c.typeNamed(d, d.Name.Name); td != nil {
		return td.Name
	}
	return ""
}

// slots lists a screen's slots for the advice.
func (c *checker) slots(screen string) string {
	for _, sc := range c.s.Screens {
		if sc.Name == screen {
			if len(sc.Slots) == 0 {
				return "this screen has none"
			}
			return "this screen has " + strings.Join(sc.Slots, ", ")
		}
	}
	return "this screen has none"
}

// publicCallers are the public methods of d whose bodies call m, by name.
func (c *checker) publicCallers(d *types.Decl, m *types.Method) []string {
	var out []string
	for _, pm := range d.Methods {
		if !pm.Public() || pm.Kind != m.Kind || !c.base(pm.Node) {
			continue
		}
		var body ast.Node
		switch n := pm.Node.(type) {
		case *ast.CommandDecl:
			body = n.Body
		case *ast.QueryDecl:
			body = n.Body
		}
		if body == nil || reflect.ValueOf(body).IsNil() {
			continue
		}
		found := false
		ast.Inspect(body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if k := c.info.Calls[call]; k != nil && k.Method == m {
					found = true
				}
			}
			return !found
		})
		if found {
			out = append(out, pm.Name)
		}
	}
	sort.Strings(out)
	return out
}

// publicName is the public form of a private method's name: refuse → Refuse.
func publicName(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func sprintf(format, arg string) string { return strings.Replace(format, "%s", arg, 1) }

// CheckContracts reports, in a customer's contract tests (*.contract.rr),
// every name of the extension's own (E1020): a contract states what the
// extension expects of the base, so it runs against the base alone.
func CheckContracts(p *module.Program, info *sema.Info) []*diag.Diagnostic {
	var bag diag.Bag
	seen := map[source.Pos]bool{}
	own := func(n ast.Node, at ast.Node, what string) {
		if n == nil || !p.FromExtension(n) || seen[at.Pos()] {
			return
		}
		seen[at.Pos()] = true
		bag.Add(diag.E1020, source.Range{Start: at.Pos(), End: at.End()}, what)
	}
	for _, f := range p.Files {
		if !f.Contract {
			continue
		}
		for _, d := range f.AST.Decls {
			ast.Inspect(d, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					if k := info.Calls[x]; k != nil {
						if k.Method != nil {
							own(k.Method.Node, x.Fun, k.Method.Name)
						} else if k.Decl != nil {
							own(k.Decl.Node, x.Fun, k.Decl.Name)
						}
					}
				case *ast.Ident:
					if o := info.Uses[x]; o != nil && o.Kind == sema.ObjField && o.Var != nil {
						if fd, ok := o.Var.Node.(*ast.FieldDecl); ok {
							own(fd, x, o.Name)
						}
					}
				}
				if te, ok := n.(ast.TypeExpr); ok {
					var d *types.Decl
					switch t := types.Unwrap(info.TypeExprs[te]).(type) {
					case *types.Value:
						d = t.Decl
					case *types.Enum:
						d = t.Decl
					case *types.ID:
						d = t.Owner
					}
					if d != nil {
						own(d.Node, te, d.Name)
					}
				}
				return true
			})
		}
	}
	return bag.List()
}

// rowType is a query's row: V of page<V> or list<V>, or the result itself.
func rowType(t types.Type) types.Type {
	switch t := t.(type) {
	case *types.Page:
		return t.Elem
	case *types.List:
		return t.Elem
	}
	return t
}
