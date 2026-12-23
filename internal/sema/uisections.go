package sema

import (
	"sort"
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/constant"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Screens across bounded contexts (compiler plan 0066): an ACL imports
// another context's screen or section under a local name, its parameters
// translated; a section is a frame primitive its members are put into,
// the screens that declare themselves in it.

var (
	textImportTarget  = "no screen %s in context %s"
	textImportSection = "no section %s in context %s"
	textImportPath    = "an imported %s is Context.Name: the context of the ACL's source and its %s"
	textImportSource  = "an ACL imports from its source: %s, not %s"
	textNotExported   = "%s is not exported: mark it @exported for other contexts to import it"
	textImportParam   = "%s has no parameter %q"
	textImportMissing = "%s needs parameter %s: pass it, %s(%s: …)"
	textImportArg     = "%q translates to %s a local parameter as is (%s), an id or an enum 1:1 (%s), or a constant"
	textImportType    = "%q of %s is %s, but %s gives %s"
	textImportUnused  = "parameter %q of the imported section is passed to none of %s's: the members could not get it"
	textNoSection     = "no section %q"
	textMemberOrder   = "a member's order is a whole number: in %s(order: 10)"
	textMemberOrderTw = "the order %d of section %s is %s's already"
	textMemberParams  = "a member of %s has the section's parameters %s, but %s has %s"
	textSectionFrame  = "%s does not frame a section: its declaration has binds(section)"
	textSectionShared = "a section in src/sections/ is shared by the project: it has no parameters and reads nothing; a context's section may"
	textSectionReads  = "the title of %s reads a query of the record: reads Type.Query"
	textSectionEmpty  = "section %s has no members: a screen joins it with screen X in %s(order: n)"
	textFrameParam    = "the frame's parameters are constants"
	textImportApp     = "app %s shows %s, imported from %s, but none of its nodes is open to the app's members: add the context's actor to the app"
	textEmbedCycle    = "screen %s embeds itself: %s"
)

// findSection looks up a section by name from where it is written.
func (u *UI) findSection(c *checker, at ast.Node, name string) *Section {
	d := c.find1(at, name)
	if d == nil || d.Kind != types.SectionDecl {
		return nil
	}
	c.checkSeen(at, d)
	for _, s := range u.Sections {
		if s.Decl == d {
			return s
		}
	}
	return nil
}

// find1 finds a declaration by one name, with no visibility error.
func (c *checker) find1(at ast.Node, name string) *types.Decl {
	d, n := c.find(at, []string{name})
	if n != 1 {
		return nil
	}
	return d
}

// uiSections collects the sections, resolves the imports of screens and
// sections, the members of sections and their frames.
func (c *checker) uiSections(u *UI) {
	for _, d := range c.info.DeclList {
		n, ok := d.Node.(*ast.SectionDecl)
		if !ok {
			continue
		}
		s := &Section{Name: d.Name, Decl: d, Node: n, Params: d.Params, Exported: n.Exported.IsValid()}
		s.Title = c.sectionTitle(n)
		if n.Icon != nil {
			s.Icon = n.Icon.Name
		}
		u.Sections = append(u.Sections, s)
	}
	for _, d := range c.info.DeclList {
		n, ok := d.Node.(*ast.ScreenDecl)
		if !ok || n.Import == nil {
			continue
		}
		s := u.screens[d.Name]
		target := c.importTarget(u, n.Import, "screen", d.Context)
		if target == nil {
			continue
		}
		ts := u.screens[target.Name]
		if ts == nil || ts.Import != nil {
			continue
		}
		if !ts.Exported {
			c.bag.Add(diag.E0721, rangeOf(n.Import), diag.Message{Format: textNotExported, Args: []any{ts.Name}})
		}
		s.Import = &Import{Screen: ts, Args: c.importArgs(n.Import, ts.Name, s.Params, ts.Params)}
	}
	for _, s := range u.Sections {
		n := s.Node
		if n.Import == nil {
			continue
		}
		target := c.importTarget(u, n.Import, "section", s.Decl.Context)
		if target == nil {
			continue
		}
		var ts *Section
		for _, o := range u.Sections {
			if o.Decl == target {
				ts = o
			}
		}
		if ts == nil || ts.Import != nil {
			continue
		}
		if !ts.Exported {
			c.bag.Add(diag.E0721, rangeOf(n.Import), diag.Message{Format: textNotExported, Args: []any{ts.Name}})
		}
		s.Import = &Import{Section: ts, Args: c.importArgs(n.Import, ts.Name, s.Params, ts.Params)}
		// Every local parameter goes to the section, or a member in it could not get its value.
		for _, p := range s.Params {
			if !passed(s.Import, p.Name) {
				c.bag.Add(diag.E0721, rangeOf(n.Name), diag.Message{Format: textImportUnused, Args: []any{p.Name, ts.Name}})
			}
		}
	}
	for _, s := range u.Sections {
		if s.Import == nil {
			c.sectionFrame(u, s)
		}
	}
	for _, s := range u.Screens {
		if s.Node.In != nil {
			c.member(u, s)
		}
	}
	for _, s := range u.Sections {
		sort.SliceStable(s.Members, func(i, j int) bool { return s.Members[i].Order < s.Members[j].Order })
		if s.Import == nil && len(s.Members) == 0 {
			c.bag.Add(diag.E0722, rangeOf(s.Node.Name), diag.Message{Format: textSectionEmpty, Args: []any{s.Name, s.Decl.Short}})
		}
	}
}

func passed(im *Import, local string) bool {
	for _, a := range im.Args {
		if a != nil && a.Local == local {
			return true
		}
	}
	return false
}

// importTarget resolves the declaration an ACL's import names: a screen or
// a section of the ACL's source context.
func (c *checker) importTarget(u *UI, im *ast.Import, what, ctx string) *types.Decl {
	_ = u
	_ = ctx
	src := c.aclAt(im)
	if len(im.Path) != 2 {
		c.bag.Add(diag.E0721, rangeOf(im), diag.Message{Format: textImportPath, Args: []any{what, what}})
		return nil
	}
	if src == "" || im.Path[0].Name != src {
		c.bag.Add(diag.E0721, rangeOf(im.Path[0]), diag.Message{Format: textImportSource, Args: []any{src, im.Path[0].Name}})
		return nil
	}
	d := c.short(src, im.Path[1].Name)
	kind := types.ScreenDecl
	format := textImportTarget
	if what == "section" {
		kind, format = types.SectionDecl, textImportSection
	}
	if d == nil || d.Kind != kind {
		c.bag.Add(diag.E0721, rangeOf(im.Path[1]), diag.Message{Format: format, Args: []any{im.Path[1].Name, src}})
		return nil
	}
	return d
}

// importArgs checks the translation of an import's parameters: each of the
// target's required parameters is given, as a local parameter as is, an id
// or an enum translated 1:1 from one, or a constant.
func (c *checker) importArgs(im *ast.Import, target string, local, params []*types.Var) map[string]*ImportArg {
	out := map[string]*ImportArg{}
	byName := map[string]*types.Var{}
	for _, p := range params {
		byName[p.Name] = p
	}
	locals := map[string]*types.Var{}
	for _, p := range local {
		locals[p.Name] = p
	}
	if im.Args != nil {
		for _, a := range im.Args.Args {
			if a.Name == nil {
				c.bag.Add(diag.E0010, rangeOf(a.Value), quoteName(target))
				continue
			}
			p := byName[a.Name.Name]
			if p == nil {
				c.bag.Add(diag.E0721, rangeOf(a.Name), diag.Message{Format: textImportParam, Args: []any{target, a.Name.Name}})
				continue
			}
			if arg := c.importArg(a.Value, p, target, locals); arg != nil {
				out[p.Name] = arg
			}
		}
	}
	// A parameter not written is the local one of the same name, when there is one.
	for _, p := range params {
		if _, ok := out[p.Name]; ok {
			continue
		}
		if l := locals[p.Name]; l != nil && identical(types.Unwrap(l.Type), types.Unwrap(p.Type)) {
			out[p.Name] = &ImportArg{Local: l.Name}
			continue
		}
		if required(p) {
			c.bag.Add(diag.E0721, rangeOf(im), diag.Message{Format: textImportMissing, Args: []any{target, p.Name, target, p.Name}})
		}
	}
	return out
}

// importArg checks one translated parameter.
func (c *checker) importArg(e ast.Expr, p *types.Var, target string, locals map[string]*types.Var) *ImportArg {
	want := types.Unwrap(p.Type)
	bad := func() *ImportArg {
		c.bag.Add(diag.E0721, rangeOf(e), diag.Message{Format: textImportArg, Args: []any{p.Name, target, "baseId", "Knowledge.KnowledgeBase.Id(baseId)"}})
		return nil
	}
	switch x := e.(type) {
	case *ast.Ident:
		if l := locals[x.Name]; l != nil {
			if !identical(types.Unwrap(l.Type), want) {
				c.bag.Add(diag.E0721, rangeOf(e), diag.Message{Format: textImportType, Args: []any{p.Name, target, p.Type.String(), x.Name, l.Type.String()}})
				return nil
			}
			return &ImportArg{Local: l.Name}
		}
	case *ast.CallExpr:
		// Knowledge.KnowledgeBase.Id(baseId), CarClass(cls): a 1:1 translation.
		if x.Args != nil && len(x.Args.Args) == 1 && x.Args.Args[0].Name == nil {
			if id, ok := x.Args.Args[0].Value.(*ast.Ident); ok {
				if l := locals[id.Name]; l != nil {
					got := c.translatedType(x.Fun)
					if got == nil {
						return bad()
					}
					if !identical(got, want) {
						c.bag.Add(diag.E0721, rangeOf(e), diag.Message{Format: textImportType, Args: []any{p.Name, target, p.Type.String(), id.Name, got.String()}})
						return nil
					}
					if !sameShape(types.Unwrap(l.Type), got) {
						return bad()
					}
					return &ImportArg{Local: l.Name}
				}
			}
		}
	}
	// A constant: a literal, an enum value.
	b := c.newBody(ctxUI, nil, nil)
	t := b.expr(e, p.Type)
	if types.IsInvalid(t) {
		return nil
	}
	v, ok := constant.Eval(e, &constEnv{c: c})
	if !ok {
		return bad()
	}
	return &ImportArg{Const: &Expr{X: e, Type: p.Type, Const: v, IsConst: true}}
}

// translatedType is the type a 1:1 translation gives: Ctx.Type.Id is the
// id of Type, an enum's name its values.
func (c *checker) translatedType(fun ast.Expr) types.Type {
	path := dotted(fun)
	if len(path) == 0 {
		return nil
	}
	if path[len(path)-1] == "Id" && len(path) > 1 {
		if d := c.lookup(fun, path[:len(path)-1]...); d != nil && d.ID != nil {
			return d.ID
		}
		return nil
	}
	if d := c.lookup(fun, path...); d != nil && d.Kind == types.EnumDecl {
		return &types.Enum{Decl: d}
	}
	return nil
}

// sameShape: a translation 1:1 takes an id to an id and an enum to an enum.
func sameShape(from, to types.Type) bool {
	_, fid := from.(*types.ID)
	_, tid := to.(*types.ID)
	_, fen := from.(*types.Enum)
	_, ten := to.(*types.Enum)
	return fid && tid || fen && ten
}

// sectionFrame resolves a section's frame primitive and the query its
// title reads.
func (c *checker) sectionFrame(u *UI, s *Section) {
	n := s.Node
	shared := s.Decl.Context == ""
	if shared && (len(s.Params) > 0 || n.Reads != nil) {
		c.bag.Add(diag.E0722, rangeOf(n.Name), textSectionShared)
	}
	name := "SectionTabs"
	var at ast.Node = n.Name
	var args *ast.ArgList
	if n.Frame != nil {
		name, at, args = n.Frame.Name.Name, n.Frame.Name, n.Frame.Args
	}
	p := u.prim(at, name)
	if p == nil {
		c.bag.Add(diag.E0722, rangeOf(at), diag.Message{Format: textUIUnknown, Args: []any{name}})
		return
	}
	if p.Binds != BindSection {
		c.bag.Add(diag.E0722, rangeOf(at), diag.Message{Format: textSectionFrame, Args: []any{p.Name}})
		return
	}
	s.Frame = p
	l := &layout{c: c, ui: u}
	params := &uiScope{}
	for _, prm := range s.Params {
		params.add(prm.Name, prm.Type, SrcParam, nil, prm.Node, prm)
	}
	x := (&uiCtx{scopes: []*uiScope{params}}).only(textUIRoot)
	node := &Node{Prim: p}
	l.primArgs(x, node, args, subst{}, at, true)
	for _, v := range node.Params {
		if v.Value != nil && !v.Value.IsConst {
			c.bag.Add(diag.E0722, rangeOf(at), textFrameParam)
		}
	}
	s.FrameParams = node.Params
	if b := n.Reads; b != nil {
		if b.Method == nil || b.Target != nil {
			c.bag.Add(diag.E0722, rangeOf(b), diag.Message{Format: textSectionReads, Args: []any{s.Name}})
			return
		}
		owner, m := l.method(b.Type, b.Method)
		if m == nil {
			return
		}
		if m.Kind != types.Query {
			c.bag.Add(diag.E0722, rangeOf(b), diag.Message{Format: textSectionReads, Args: []any{s.Name}})
			return
		}
		q := &Node{Prim: p, Owner: owner, Method: m}
		s.ReadsOwner, s.ReadsMethod = owner, m
		s.ReadsArgs = l.methodArgs(x, q, m, b.Args, nil, b)
		for _, a := range s.ReadsArgs {
			if a.Input && a.Source == SrcInput && !a.Default {
				c.bag.Add(diag.E0722, rangeOf(b), diag.Message{Format: textUIScreenArgs, Args: []any{s.Name, a.Name, owner.Short + "." + m.Name, a.Name}})
			}
		}
	}
}

// member puts a screen into the section it declares itself in.
func (c *checker) member(u *UI, s *Screen) {
	n := s.Node
	sec := u.findSection(c, n.In, n.In.Name)
	if sec == nil {
		d := c.bag.Add(diag.E0722, rangeOf(n.In), diag.Message{Format: textNoSection, Args: []any{n.In.Name}})
		var cands []string
		for _, o := range u.Sections {
			cands = append(cands, o.Decl.Short)
		}
		if h := closest(n.In.Name, cands); h != "" {
			d.Hint(hintDidYouMean, h)
		}
		return
	}
	order, ok := 0, false
	if n.InArgs != nil {
		for _, a := range n.InArgs.Args {
			if a.Name != nil && a.Name.Name == "order" {
				if lit, isLit := a.Value.(*ast.BasicLit); isLit {
					if v, err := strconv.Atoi(lit.Value); err == nil {
						order, ok = v, true
					}
				}
				continue
			}
			c.bag.Add(diag.E0722, rangeOf(a.Value), diag.Message{Format: textMemberOrder, Args: []any{sec.Decl.Short}})
		}
	}
	if !ok {
		c.bag.Add(diag.E0722, rangeOf(n.In), diag.Message{Format: textMemberOrder, Args: []any{sec.Decl.Short}})
		return
	}
	// A member has its section's parameters (the local ones of an ACL's section).
	if !sameVars(sec.Params, s.Params) {
		c.bag.Add(diag.E0722, rangeOf(n.In), diag.Message{Format: textMemberParams,
			Args: []any{sec.Decl.Short, paramList(sec.Params), s.Decl.Short, paramList(s.Params)}})
		return
	}
	real := sec.Real()
	for _, m := range real.Members {
		if m.Order == order {
			c.bag.Add(diag.E0722, rangeOf(n.In), diag.Message{Format: textMemberOrderTw, Args: []any{order, real.Name, m.Name}}).
				Note(rangeOf(m.Node.In), noteDeclared)
			return
		}
	}
	s.Section, s.Order = sec, order
	real.Members = append(real.Members, s)
}

func sameVars(a, b []*types.Var) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || !identical(a[i].Type, b[i].Type) {
			return false
		}
	}
	return true
}

func paramList(ps []*types.Var) string {
	if len(ps) == 0 {
		return "()"
	}
	var out []string
	for _, p := range ps {
		out = append(out, p.Name+" "+p.Type.String())
	}
	return "(" + strings.Join(out, ", ") + ")"
}

// fromSection is a member's parameter as the section's: the section's
// parameter it takes or a constant (an ACL's section translates them).
func fromSection(m *Screen, param string) *ImportArg {
	if m.Section == nil || m.Section.Import == nil {
		return &ImportArg{Local: param}
	}
	// The ACL's section passes its parameter p to the section's q: the member's p is the section's q.
	for q, a := range m.Section.Import.Args {
		if a != nil && a.Local == param {
			return &ImportArg{Local: q}
		}
	}
	return nil
}

// toSection is a section's parameter as member m's: the member's
// parameter or a constant.
func toSection(m *Screen, param string) *ImportArg {
	if m.Section == nil || m.Section.Import == nil {
		return &ImportArg{Local: param}
	}
	return m.Section.Import.Args[param]
}

// memberArgs are the arguments of a link from member from to member to:
// to's parameters from from's, through the section's.
func memberArgs(from, to *Screen) []*Arg {
	var out []*Arg
	for _, p := range to.Params {
		sp := fromSection(to, p.Name)
		if sp == nil {
			continue
		}
		var a *ImportArg = sp
		if sp.Const == nil {
			a = toSection(from, sp.Local)
		}
		if a == nil {
			continue
		}
		out = append(out, importedArg(p, a, func(local string) *Arg {
			for _, fp := range from.Params {
				if fp.Name == local {
					return &Arg{Name: local, Type: fp.Type, Source: SrcParam, Field: local}
				}
			}
			return nil
		}))
	}
	return compact(out)
}

func compact(args []*Arg) []*Arg {
	out := args[:0]
	for _, a := range args {
		if a != nil {
			out = append(out, a)
		}
	}
	return out
}

// importedArg is target parameter p's argument by its translation: the
// local parameter's argument renamed, or the constant.
func importedArg(p *types.Var, ia *ImportArg, local func(string) *Arg) *Arg {
	if ia.Const != nil {
		return &Arg{Name: p.Name, Type: p.Type, Source: SrcExpr, Expr: ia.Const.X, Code: ia.Const, Param: p}
	}
	la := local(ia.Local)
	if la == nil {
		return nil
	}
	a := *la
	a.Name, a.Type, a.Param = p.Name, p.Type, p
	return &a
}

// goTo is where a transition to screen s goes and with what: an imported
// screen's target with the parameters translated, else s.
func (l *layout) goTo(x *uiCtx, s *Screen, args *ast.ArgList, at ast.Node) (*Screen, []*Arg) {
	local := l.screenArgs(x, s, args, at)
	im := s.Import
	if im == nil || im.Screen == nil {
		return s, local
	}
	var out []*Arg
	for _, p := range im.Screen.Params {
		ia := im.Args[p.Name]
		if ia == nil {
			continue
		}
		out = append(out, importedArg(p, ia, func(name string) *Arg {
			for _, a := range local {
				if a.Name == name {
					return a
				}
			}
			return nil
		}))
	}
	return im.Screen, compact(out)
}

// sectionRef is a line that names a section, in a menu or as a link's
// target: it opens the section's first member (the runtime takes the
// first the caller sees), with the members' links.
func (l *layout) sectionRef(x *uiCtx, n *ast.PrimNode, parent *Node, sec *Section) *Node {
	node := l.newNode(NodeScreen, n, parent)
	real := sec.Real()
	node.Section = real
	if len(real.Members) == 0 {
		return node
	}
	// The section's parameters from the scope, as a screen's are.
	pseudo := &Screen{Name: sec.Name, Decl: sec.Decl, Params: sec.Params}
	args := l.screenArgs(x, pseudo, n.Args, n.Name)
	for _, m := range real.Members {
		var margs []*Arg
		for _, p := range m.Params {
			sp := fromSection(m, p.Name)
			if sp == nil {
				continue
			}
			a := sp
			if sec.Import != nil {
				// An ACL's section: the section's parameter from the local ones.
				a = sec.Import.Args[sp.Local]
			}
			if a == nil {
				continue
			}
			margs = append(margs, importedArg(p, a, func(name string) *Arg {
				for _, sa := range args {
					if sa.Name == name {
						return sa
					}
				}
				return nil
			}))
		}
		node.Members = append(node.Members, &MemberLink{Screen: m, Args: compact(margs)})
	}
	node.To, node.ToArgs = real.Members[0], node.Members[0].Args
	l.cond(x, node, n.Cond)
	if n.Label != nil {
		node.Label = n.Label.Value
	}
	return node
}

// frame puts a member's lines into its section's frame primitive: the
// title's query bound to the member's parameters, the links to the
// members.
func (l *layout) frame(s *Screen, nodes []*Node) []*Node {
	sec := s.Section.Real()
	if sec.Frame == nil {
		return nodes
	}
	f := &Node{Kind: NodePrimitive, Screen: s, Prim: sec.Frame, Params: sec.FrameParams, Frame: true, Section: sec, Subst: map[string]types.Type{}}
	if sec.ReadsMethod != nil {
		f.Owner, f.Method = sec.ReadsOwner, sec.ReadsMethod
		for _, a := range sec.ReadsArgs {
			if a.Source != SrcParam {
				f.Args = append(f.Args, a)
				continue
			}
			ia := toSection(s, a.Field)
			if ia == nil {
				continue
			}
			na := importedArg(a.Param, ia, func(local string) *Arg {
				for _, p := range s.Params {
					if p.Name == local {
						return &Arg{Name: local, Type: p.Type, Source: SrcParam, Field: local}
					}
				}
				return nil
			})
			if na != nil {
				f.Args = append(f.Args, na)
			}
		}
	}
	for _, m := range sec.Members {
		f.Members = append(f.Members, &MemberLink{Screen: m, Args: memberArgs(s, m)})
	}
	for _, n := range nodes {
		n.Parent = f
	}
	f.Children = nodes
	return []*Node{f}
}

// embedCycles reports a screen that embeds itself, directly or through others.
func (c *checker) embedCycles(u *UI) {
	embeds := map[*Screen][]*Node{}
	var walk func(s *Screen, list []*Node)
	walk = func(s *Screen, list []*Node) {
		for _, n := range list {
			if n.Prim != nil && n.Prim.Name == "EmbedScreen" && n.To != nil {
				embeds[s] = append(embeds[s], n)
			}
			walk(s, n.Children)
		}
	}
	for _, s := range u.Screens {
		walk(s, s.Nodes)
	}
	for _, s := range u.Screens {
		seen := map[*Screen]bool{}
		var path []string
		var visit func(t *Screen) *Node
		visit = func(t *Screen) *Node {
			for _, n := range embeds[t] {
				path = append(path, n.To.Decl.Short)
				if n.To == s {
					return n
				}
				if !seen[n.To] {
					seen[n.To] = true
					if hit := visit(n.To); hit != nil {
						return hit
					}
				}
				path = path[:len(path)-1]
			}
			return nil
		}
		if n := visit(s); n != nil && n.Screen == s {
			c.bag.Add(diag.E0721, nodeRange(n.AST), diag.Message{Format: textEmbedCycle, Args: []any{s.Decl.Short, s.Decl.Short + " → " + strings.Join(path, " → ")}})
		}
	}
}

// importedApps checks that an app showing an imported screen can show it:
// one of the screen's nodes is open to the app's members.
func (c *checker) importedApps(u *UI) {
	for _, a := range u.Apps {
		for _, s := range a.Screens {
			if at := a.imported[s]; at != nil && !c.anyOpen(a, s.Nodes) {
				c.bag.Add(diag.E0721, rangeOf(at), diag.Message{Format: textImportApp, Args: []any{a.Name, s.Name, s.Decl.Context}})
			}
		}
	}
}

func (c *checker) anyOpen(a *App, nodes []*Node) bool {
	for _, n := range nodes {
		if n.Bound() && c.callable(a, n.Owner, n.Method) {
			return true
		}
		if !n.Bound() && n.Prim != nil && n.Prim.Name == "EmbedScreen" {
			return true
		}
		if c.anyOpen(a, n.Children) {
			return true
		}
	}
	return false
}

var textSectionTitle = "the title of %s names the fields of the record it reads: {name}, with reads Type.Query"

// sectionTitle is a section's @title as the runtime formats it: "{name}"
// takes the field of the data its frame reads.
func (c *checker) sectionTitle(n *ast.SectionDecl) string {
	switch t := n.Title.(type) {
	case *ast.BasicLit:
		return t.Value
	case *ast.InterpString:
		var b strings.Builder
		for _, part := range t.Parts {
			if part.X == nil {
				b.WriteString(part.Text)
				continue
			}
			id, ok := part.X.(*ast.Ident)
			if !ok || n.Reads == nil {
				c.bag.Add(diag.E0722, rangeOf(part.X), diag.Message{Format: textSectionTitle, Args: []any{n.Name.Name}})
				continue
			}
			b.WriteString("{" + id.Name + "}")
		}
		return b.String()
	}
	return ""
}
