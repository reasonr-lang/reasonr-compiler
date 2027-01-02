package format

import (
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
)

func (p *printer) decl(d ast.Decl) doc {
	switch d := d.(type) {
	case *ast.RoleDecl:
		return cat(text("role "), p.ident(d.Name))
	case *ast.FeatureDecl:
		return cat(text("feature "), p.ident(d.Name), text("(since: "), p.lit(d.Date), text(")"))
	case *ast.AnnotationDecl:
		return cat(text("annotation "), p.ident(d.Name), p.params(d.Params))
	case *ast.PermissionsDecl:
		return cat(text("permissions("), p.ident(d.Name), text(", "), p.expr(d.List), text(")"))
	case *ast.EnumDecl:
		return cat(text("enum "), p.ident(d.Name), p.trailing(d.Name.End()),
			body(p, d.Values, func(v *ast.EnumValue) doc {
				if v.Was != nil {
					return cat(text("@was("), p.ident(v.Was), text(") "), p.ident(v.Name))
				}
				return p.ident(v.Name)
			}))
	case *ast.ValueDecl:
		return p.typeDecl("value ", d.Name, d.Members)
	case *ast.EntityDecl:
		if start := declStart(d); start < d.Keyword && p.hasComments(start, d.Keyword) {
			// Comments among the annotations: they stay as written, the
			// comments with them, or a "##" would document another line.
			for i := p.firstFrom(start); i < len(p.comments) && p.comments[i].Pos < d.Keyword; i++ {
				p.use(i)
			}
			kw := cat(p.verbatim(start, d.Keyword), text("aggregate "))
			if d.IsActor {
				kw = cat(p.verbatim(start, d.Keyword), text("actor "))
			}
			return p.traitsDecl(kw, d.Name, nil, d.Traits, d.Members)
		}
		switch {
		case d.IsActor:
			kw := cat(p.typeMarks(d.Marks), text("actor "))
			if d.Configurable.IsValid() {
				kw = cat(p.typeMarks(d.Marks), text("@configurable"), hardline, text("actor "))
			}
			return p.traitsDecl(kw, d.Name, nil, d.Traits, d.Members)
		case d.IsAggregate:
			return p.traitsDecl(cat(p.typeMarks(d.Marks), text("aggregate ")), d.Name, nil, d.Traits, d.Members)
		case d.Owner != nil:
			return cat(text("entity "), p.ident(d.Owner), text("."), p.ident(d.Name), p.trailing(d.Name.End()), members(p, d.Members, p.member))
		}
		return p.typeDecl("entity ", d.Name, d.Members)
	case *ast.ProjectionDecl:
		return p.typeDecl("projection ", d.Name, d.Members)
	case *ast.ExternalDecl:
		return cat(text("external"), p.access(d.Access), text(" "), p.ident(d.Name), p.trailing(d.Name.End()), members(p, d.Members, p.member))
	case *ast.FakeDecl:
		return p.typeDecl("fake ", d.Name, d.Members)
	case *ast.ACLDecl:
		return p.typeDecl("acl ", d.Source, d.Members)
	case *ast.AppDecl:
		return p.app(d)
	case *ast.ScreenDecl:
		return p.screen(d)
	case *ast.SectionDecl:
		return p.sectionDecl(d)
	case *ast.PatternDecl:
		return p.pattern(d)
	case *ast.TourDecl:
		return p.tour(d)
	case *ast.DefaultDecl:
		return p.defaultDecl(d)
	case *ast.PrimitiveDecl:
		return p.primitive(d)
	case *ast.TextsDecl:
		return p.texts(d)
	case *ast.MigrationDecl:
		return cat(text("migration "), p.ident(d.Name), p.trailing(d.Name.End()), p.stmts(d.Body))
	case *ast.NativeDecl:
		return p.typeDecl("native ", d.Name, d.Members)
	case *ast.TraitDecl:
		return p.traitsDecl(text("trait "), d.Name, d.Params, d.Traits, d.Members)
	case *ast.RollupDecl:
		head := cat(text("rollup "), p.ident(d.Name), text(" from "+d.Type.Name+"."+d.Event.Name))
		var body concat
		if len(d.Keys) > 0 {
			var keys concat
			for i, k := range d.Keys {
				if i > 0 {
					keys = append(keys, text(", "))
				}
				keys = append(keys, text(k.Name.Name+" "), p.expr(k.Value))
			}
			body = append(body, hardline, text("group "), keys)
		}
		for _, m := range d.Measures {
			body = append(body, hardline, text(m.Name.Name+" "), p.expr(m.Value))
		}
		return cat(head, indent(body))
	case *ast.ScopeDecl:
		var anns doc
		if d.Default {
			anns = cat(text("@default"), hardline)
		}
		head := cat(anns, text("scope "), p.ident(d.Name), p.params(d.Params), text(" "), p.ident(d.Target))
		return cat(head, p.trailing(d.Target.End()), p.stmts(d.Body))
	case *ast.TestDecl:
		return p.test(d)
	case *ast.CourseDecl:
		head := cat(text("course "), p.lit(d.Name), text(" ("), p.ident(d.Role), text(")"))
		return cat(head, p.trailing(d.Role.End()+1), body(p, d.Lessons, func(l *ast.BasicLit) doc { return cat(p.lit(l), p.trailing(l.End())) }))
	case *ast.ExtendDecl:
		if d.IsScreen() {
			// A part per declaration: extend MyOrder.Actions.
			var out concat
			for i, in := range d.Ins {
				if i > 0 {
					out = append(out, hardline, hardline)
				}
				out = append(out, text("extend "), p.ident(d.Name), text("."), p.ident(in.Part), p.trailing(in.Part.End()), p.nodes(in.Nodes))
			}
			return out
		}
		return p.typeDecl("extend ", d.Name, d.Members)
	case *ast.ExcludeDecl:
		return cat(text("exclude(test: "), p.lit(d.Test), text(", reason: "), p.lit(d.Reason), text(")"))
	case *ast.TrustDecl:
		return cat(text("trust("), p.ident(d.Level), text(")"))
	case *ast.LetDecl:
		return p.stmt(d.Let)
	}
	panic("format: unexpected declaration")
}

// traitsDecl prints a type or a trait with type parameters and traits (plan 0030).
func (p *printer) traitsDecl(kw doc, name *ast.Ident, params []*ast.Ident, traits *ast.TraitList, ms []ast.Member) doc {
	head := cat(kw, p.ident(name))
	end := name.End()
	if len(params) > 0 && p.hasComments(name.End(), params[len(params)-1].End()+1) {
		// Comments among the parameters stay with them, as written.
		end = params[len(params)-1].End() + 1
		for i := p.firstFrom(name.End()); i < len(p.comments) && p.comments[i].Pos < end; i++ {
			p.use(i)
		}
		head = cat(head, p.verbatim(name.End(), end))
	} else if len(params) > 0 {
		head = cat(head, text("<"))
		for i, x := range params {
			if i > 0 {
				head = cat(head, text(", "))
			}
			head = cat(head, p.ident(x))
		}
		head = cat(head, text(">"))
		end = params[len(params)-1].End() + 1
	}
	if traits != nil {
		// Its comments stay in the list; a "##" after the header documents
		// the declaration however many lines it has (headerDoc), and the
		// list joins.
		head = cat(head, listOf(p, false, false, "(", traits.Lparen, traits.List, traits.Rparen, ")", p.typ))
		end = traits.End()
	}
	return cat(head, p.trailing(end), members(p, ms, p.member))
}

// title is @title("…") on its own line above a member, or nothing.
func (p *printer) title(x ast.Expr) doc {
	if x == nil {
		return nil
	}
	return cat(text("@title("), p.expr(x), text(")"), hardline)
}

// mcp prints @mcp("…") or @mcp(hidden) and then sep; nothing without one.
func (p *printer) mcp(m *ast.MCP, sep doc) doc {
	switch {
	case m == nil:
		return nil
	case m.Hidden != nil:
		return cat(text("@mcp(hidden)"), sep)
	}
	return cat(text("@mcp("), p.expr(m.Text), text(")"), sep)
}

func (p *printer) typeDecl(kw string, name *ast.Ident, ms []ast.Member) doc {
	return cat(text(kw), p.ident(name), p.trailing(name.End()), members(p, ms, p.member))
}

func (p *printer) member(m ast.Member) doc {
	switch m := m.(type) {
	case *ast.IDDecl:
		return cat(text("id "), p.typ(m.Type))
	case *ast.FieldDecl:
		d := cat(p.freeTextMark(m.FreeText), p.marks(ownSensitive(m.Personal, m.FreeText), m.Was), p.fileMark(m.File), p.shardedMark(m.Sharded), p.ident(m.Name), text(" "), p.typ(m.Type))
		if m.Default != nil {
			d = cat(d, text(" = "), p.expr(m.Default))
		}
		if m.Hint != nil {
			d = cat(text("@hint("), p.lit(m.Hint), text(")"), hardline, d) // above the field (plan 0059)
		}
		return d
	case *ast.IndexDecl:
		marks := p.typeMarks(m.Marks) // before the keys: the comment after them is theirs
		d := cat(text("index "), p.ident(m.Name),
			listNoComma(p, "(", m.Lparen, m.Keys, m.Rparen, ")", p.sortKey))
		if m.Error != nil {
			d = cat(text("@unique("), p.ident(m.Error), text(")"), hardline, d)
		}
		if m.Text.IsValid() {
			d = cat(text("@text"), hardline, d)
		}
		return cat(marks, d)
	case *ast.CommandDecl:
		var anns doc
		if m.Create.IsValid() {
			anns = cat(text("@create"), hardline)
		}
		if m.When != nil {
			anns = cat(anns, text("@when"), p.markArgs(m.When.Args), hardline)
		}
		if m.Was != nil {
			anns = cat(anns, text("@was("), p.ident(m.Was), text(")"), hardline)
		}
		anns = cat(anns, p.title(m.Title), p.mcp(m.MCP, hardline))
		if m.SLO != nil {
			anns = cat(anns, text("@slo"), p.markArgs(m.SLO.Args), hardline)
		}
		if m.Rarely != nil {
			anns = cat(anns, text("@rarely"), p.markArgs(m.Rarely.Args), hardline)
		}
		if m.Prepares != nil {
			anns = cat(anns, text("@prepares"), hardline)
		}
		head := cat(anns, text("command"), p.access(m.Access), text(" "), p.ident(m.Name), p.params(m.Params))
		return cat(head, p.trailing(m.Params.End()), p.stmts(m.Body))
	case *ast.NativeFunc:
		return cat(p.ident(m.Name), p.params(m.Params), text(" "), p.typ(m.Result))
	case *ast.NativeType:
		return cat(text("type "), p.ident(m.Name))
	case *ast.EventDecl:
		d := cat(p.title(m.Title), text("event "), p.ident(m.Name), p.params(m.Params))
		if m.Body != nil {
			d = cat(d, p.trailing(m.Params.End()), p.stmts(m.Body))
		}
		return d
	case *ast.NotificationDecl:
		return cat(p.title(m.Title), text("notification "), p.ident(m.Name), p.params(m.Params))
	case *ast.ErrorDecl:
		var inv doc
		if m.Invariant.IsValid() {
			inv = cat(text("@invariant"), hardline)
		}
		d := cat(inv, p.title(m.Title), text("error "), p.ident(m.Name))
		if m.Params != nil {
			d = cat(d, p.params(m.Params))
		}
		return d
	case *ast.QueryDecl:
		var anns doc
		if m.Cache != nil {
			anns = cat(text("@cache"), p.markArgs(m.Cache.Args), hardline)
		}
		if m.Sorts != nil {
			anns = cat(anns, p.sorts(m.Sorts), hardline)
		}
		if m.Shape != nil {
			anns = cat(anns, text("@shape"), p.markArgs(m.Shape.Args), hardline)
		}
		if m.Was != nil {
			anns = cat(anns, text("@was("), p.ident(m.Was), text(")"), hardline)
		}
		anns = cat(anns, p.mcp(m.MCP, hardline))
		if m.SLO != nil {
			anns = cat(anns, text("@slo"), p.markArgs(m.SLO.Args), hardline)
		}
		if m.Rarely != nil {
			anns = cat(anns, text("@rarely"), p.markArgs(m.Rarely.Args), hardline)
		}
		head := cat(anns, text("query"), p.access(m.Access), text(" "), p.ident(m.Name), p.params(m.Params),
			text(" "), p.typ(m.Result))
		if m.Body == nil {
			return cat(head, p.trailing(m.Result.End())) // an external query
		}
		return cat(head, p.trailing(m.Result.End()), p.stmts(m.Body))
	case *ast.RuleDecl:
		head := cat(text("rule "), p.ident(m.Name), p.params(m.Params), text(" "), p.typ(m.Result))
		return cat(head, p.trailing(m.Result.End()), p.stmts(m.Body))
	case *ast.ScreenOp:
		path := func(ids []*ast.Ident) doc {
			var parts concat
			for i, id := range ids {
				if i > 0 {
					parts = append(parts, text("."))
				}
				parts = append(parts, p.ident(id))
			}
			return parts
		}
		d := cat(p.ident(m.Op), text("("), path(m.Target))
		switch {
		case m.Where != nil:
			d = cat(d, text(", "), p.ident(m.Where), text(": "), path(m.Other))
		case m.Label != nil:
			d = cat(d, text(", "), p.lit(m.Label))
		}
		return cat(d, text(")"))
	case *ast.InDecl:
		var anns doc
		if m.Sorts != nil {
			anns = cat(p.sorts(m.Sorts), hardline)
		}
		head := cat(anns, text("in "), p.ident(m.Name), p.params(m.Params), p.trailing(m.Params.Rparen+1))
		if m.Body != nil {
			return cat(head, p.stmts(m.Body))
		}
		l := &lines{p: p}
		var first, last source.Pos
		if m.Where != nil {
			x := m.Where
			first, last = m.WherePos, x.End()
			l.add(m.WherePos, x.End(), func() doc { return cat(text(".where("), p.expr(x), text(")")) })
		}
		if m.Select != nil {
			if !first.IsValid() {
				first = m.SelectPos
			}
			last = m.Select[len(m.Select)-1].End() + 1
			l.add(m.SelectPos, last, func() doc {
				var parts concat
				for i, id := range m.Select {
					if i > 0 {
						parts = append(parts, text(", "))
					}
					parts = append(parts, p.ident(id))
				}
				return cat(text(".select("), parts, text(")"))
			})
		}
		if first.IsValid() {
			l.tail(p.col(first), last)
		}
		return cat(head, indent(hardline, l.doc()))
	case *ast.OnDecl:
		var head doc = text("on ")
		for _, id := range m.Path {
			head = cat(head, p.ident(id), text("."))
		}
		if m.State != nil {
			// on enter(state), on leave(state) of a state machine
			return cat(head, p.ident(m.Event), text("("), p.ident(m.State), text(")"), p.trailing(m.State.End()), p.stmts(m.Body))
		}
		return cat(head, p.ident(m.Event), p.trailing(m.Event.End()), p.stmts(m.Body))
	case *ast.MachineDecl:
		// "##" at the end of a one-line machine stays on its line: the map does too.
		inline := p.line(m.Machine) == p.line(m.Rparen) && p.docAfter(m.Rparen)
		if !inline && p.line(m.Machine) != p.line(m.Rparen) && p.docAfter(m.Rparen) &&
			(m.Map == nil || len(m.Map.Entries) == 0 && !p.hasComments(m.Map.Lbrack, m.Map.Rbrack)) {
			// A machine over lines with "##" after it, which documents
			// nothing, and an empty map: joined, the comment would document
			// it. It stays as written.
			for i := p.firstFrom(m.Machine); i < len(p.comments) && p.comments[i].Pos < m.End(); i++ {
				p.use(i)
			}
			return p.verbatim(m.Machine, m.End())
		}
		d := cat(text("machine("), p.ident(m.Field), text(", "), p.machineMap(m.Map, inline, p.line(m.Machine)))
		if m.Start != nil {
			d = cat(d, text(", start: "), p.expr(m.Start))
		}
		return cat(d, text(")"))
	case *ast.GroupDecl:
		return cat(text("group("), p.ident(m.Name), text(", "), p.expr(m.States), text(")"))
	case *ast.TimeoutDecl:
		d := cat(text("timeout("), p.ident(m.State))
		for _, a := range m.Args {
			d = cat(d, text(", "), p.ident(a.Name), text(": "), p.expr(a.Value))
		}
		return cat(d, text(")"))
	case *ast.ScreenDecl:
		return p.screen(m) // an ACL's imported screen (plan 0066)
	case *ast.SectionDecl:
		return p.sectionDecl(m)
	case *ast.ActorAsDecl:
		head := cat(text("actor "), p.ident(m.To), text(" = "))
		for i, id := range m.From {
			if i > 0 {
				head = cat(head, text("."))
			}
			head = cat(head, p.ident(id))
		}
		if m.By != nil {
			head = cat(head, text(" by "), p.ident(m.By))
		}
		return head
	case *ast.CheckDecl:
		return cat(text("check("), p.expr(m.Cond), text(")"))
	case *ast.MethodDecl:
		head := cat(p.ident(m.Name), p.params(m.Params), text(" "), p.typ(m.Result))
		return cat(head, p.trailing(m.Result.End()), p.stmts(m.Body))
	case *ast.RequestDecl:
		if m.Stream {
			d := cat(text("stream "), p.ident(m.Name), p.params(m.Params))
			if m.Reads != nil {
				d = cat(d, text(" reads "), p.expr(m.Reads))
			}
			return d
		}
		d := cat(text("request "), p.ident(m.Name), p.params(m.Params))
		if m.Timeout != nil {
			d = cat(d, text(" timeout "), p.expr(m.Timeout))
		}
		if m.Body != nil {
			end := m.Params.End()
			if m.Timeout != nil {
				end = m.Timeout.End()
			}
			d = cat(d, p.trailing(end), p.stmts(m.Body))
		}
		return d
	}
	panic("format: unexpected member")
}

func (p *printer) access(a *ast.AccessList) doc {
	if a == nil {
		return nil
	}
	return list(p, "(", a.Lparen, a.Names, a.Rparen, ")", p.ident)
}

func (p *printer) params(l *ast.ParamList) doc {
	return list(p, "(", l.Lparen, l.List, l.Rparen, ")", p.param)
}

func (p *printer) param(prm *ast.Param) doc {
	d := cat(p.freeTextMark(prm.FreeText), p.marks(ownSensitive(prm.Personal, prm.FreeText), prm.Was), p.mcp(prm.MCP, text(" ")), p.fileMark(prm.File), p.ident(prm.Name), text(" "), p.typ(prm.Type))
	if prm.Default != nil {
		d = cat(d, text(" = "), p.expr(prm.Default))
	}
	return d
}

// shardedMark prints @sharded(n) in front of a field.
func (p *printer) shardedMark(ann *ast.Annotation) doc {
	if ann == nil {
		return nil
	}
	return cat(text("@sharded"), p.markArgs(ann.Args), text(" "))
}

// fileMark prints @file(…) in front of a field or a parameter.
// freeTextMark prints @freetext(…) (plan 0054).
func (p *printer) freeTextMark(ann *ast.Annotation) doc {
	if ann == nil {
		return nil
	}
	if ann.Args == nil {
		return text("@freetext ")
	}
	return cat(text("@freetext"), p.markArgs(ann.Args), text(" "))
}

// ownSensitive is a field's @sensitive unless @freetext(sensitive) gave it.
func ownSensitive(pers *ast.Personal, ft *ast.Annotation) *ast.Personal {
	if pers != nil && ft != nil && pers.PersonalPos == ft.Name.Pos() {
		return nil
	}
	return pers
}

func (p *printer) fileMark(ann *ast.Annotation) doc {
	if ann == nil {
		return nil
	}
	return cat(text("@file"), p.markArgs(ann.Args), text(" "))
}

// marks prints the annotations in front of a field or a parameter: @sensitive, @was(old);
// @personal of v0.7 is printed as @sensitive.
func (p *printer) marks(pers *ast.Personal, was *ast.Ident) doc {
	var d doc
	if pers != nil {
		if pers.Subject == nil {
			d = text("@sensitive ")
		} else {
			d = text("@sensitive(" + pers.Subject.String() + ") ")
		}
	}
	if was != nil {
		d = cat(d, text("@was("), p.ident(was), text(") "))
	}
	return d
}

// date prints a feature's date as a date literal: the string of v0.2 becomes date"…".

// typeMarks prints semantic annotations, each on its own line (plan 0026).
func (p *printer) typeMarks(list []*ast.Annotation) doc {
	var d doc
	for _, a := range list {
		d = cat(d, text("@"+a.Name.Name))
		if a.Args != nil {
			d = cat(d, p.markArgs(a.Args))
		}
		// Its line's comment stays there: a "##" after the annotations
		// documents what they annotate.
		d = cat(d, p.trailingNext(a.End()), hardline)
	}
	return d
}

// sorts prints @sorts(name: [keys], …) on one line.
func (p *printer) sorts(a *ast.Annotation) doc {
	var opts []string
	for _, o := range a.Sorts {
		var keys []string
		for _, k := range o.Keys {
			if k.Desc() {
				keys = append(keys, "desc("+k.Path.String()+")")
			} else {
				keys = append(keys, k.Path.String())
			}
		}
		opts = append(opts, o.Name.Name+": ["+strings.Join(keys, ", ")+"]")
	}
	return text("@sorts(" + strings.Join(opts, ", ") + ")")
}

func (p *printer) sortKey(k *ast.SortKey) doc {
	if k.Path == nil {
		if k.Desc() {
			return cat(text("desc("), p.expr(k.Expr), text(")"))
		}
		return p.expr(k.Expr)
	}
	if k.Desc() {
		return text("desc(" + k.Path.String() + ")")
	}
	return text(k.Path.String())
}

// ---------------------------------------------------------------------------
// Tests

func (p *printer) test(d *ast.TestDecl) doc {
	var items []ast.Node
	var anns doc
	if d.Features != nil {
		var names concat
		for i, name := range d.Features.Names {
			if i > 0 {
				names = append(names, text(", "))
			}
			names = append(names, p.ident(name))
		}
		anns = cat(text("@feature("), names, text(")"), hardline)
	}
	if d.Lesson != nil {
		anns = cat(text("@lesson("), p.lit(d.Lesson), text(")"), hardline, anns)
	}
	if d.Required.IsValid() {
		anns = cat(text("@required"), hardline, anns)
	}
	if d.Pending != nil {
		anns = cat(text("@pending("), p.lit(d.Pending), text(")"), hardline, anns)
	}
	if d.Demo {
		var steps []ast.TestStep
		if d.Given != nil {
			steps = d.Given.Steps
		}
		return cat(text("demo "), p.lit(d.Name), p.trailing(d.Name.End()), body(p, steps, p.testStep))
	}
	for _, s := range d.Setup {
		items = append(items, s)
	}
	if d.Given != nil {
		items = append(items, d.Given)
	}
	if d.When != nil {
		items = append(items, d.When)
	}
	if d.Then != nil {
		items = append(items, d.Then)
	}
	return cat(anns, text("test "), p.lit(d.Name), p.trailing(d.Name.End()), body(p, items, p.testItem))
}

func (p *printer) testItem(n ast.Node) doc {
	switch n := n.(type) {
	case *ast.GivenBlock:
		return p.section("given", n.Given, n.Steps)
	case *ast.WhenBlock:
		return p.section("when", n.When, n.Steps)
	case *ast.ThenBlock:
		return cat(text("then"), p.trailing(n.Then+source.Pos(len("then"))), body(p, n.Items, p.thenItem))
	case *ast.TestFeatures:
		var d doc = text("feature ")
		for i, name := range n.Names {
			if i > 0 {
				d = cat(d, text(", "))
			}
			d = cat(d, p.ident(name))
		}
		return d
	case ast.Stmt:
		return p.stmt(n)
	}
	panic("format: unexpected test part")
}

func (p *printer) section(word string, pos source.Pos, steps []ast.TestStep) doc {
	return cat(text(word), p.trailing(pos+source.Pos(len(word))), body(p, steps, p.testStep))
}

func (p *printer) testStep(s ast.TestStep) doc {
	switch s := s.(type) {
	case *ast.TestCall:
		if p.docInside(s.Pos(), s.End()) {
			// A "##" on a line inside the step, neither its first nor its
			// last: joined or broken anew, the step would move it to one
			// of them and take it for its text. It stays as written.
			for i := p.firstFrom(s.Pos()); i < len(p.comments) && p.comments[i].Pos < s.End(); i++ {
				p.use(i)
			}
			return p.verbatim(s.Pos(), s.End())
		}
		if s.Doc != nil && len(s.Doc.List) == 1 && p.line(s.Doc.List[0].Pos) != p.line(s.Pos()) {
			// The "##" text at the end of the step's last line is the
			// step's: it stays at its end, wherever the step breaks.
			// It is held while the step prints: no list takes it, and they
			// see it after them (docAfter) as when the step is on one
			// line, and break the same way.
			if i := p.firstFrom(s.Doc.List[0].Pos); i < len(p.comments) && !p.used[i] {
				p.use(i)
				p.held = i + 1
				d := p.testCall(s)
				p.held = 0
				c := p.comments[i]
				return cat(d, suffix{text: commentText(c), col: p.col(c.Pos)})
			}
		}
		return p.testCall(s)
	case *ast.TimeOffset:
		return p.timeOffset(s)
	case *ast.TestStmt:
		return p.stmt(s.Stmt)
	case *ast.Meanwhile:
		return p.section("meanwhile", s.Meanwhile, s.Steps)
	}
	panic("format: unexpected test step")
}

// docInside reports whether a "##" stands at the end of a line between the
// first line of [from, to) and its last.
func (p *printer) docInside(from, to source.Pos) bool {
	first, last := p.line(from), p.line(to)
	for i := p.firstFrom(from); i < len(p.comments) && p.comments[i].Pos < to; i++ {
		if l := p.line(p.comments[i].Pos); p.comments[i].Doc && l != first && l != last {
			return true
		}
	}
	return false
}

// timeOffset prints a clock shift with a sign: clock(+20s), clock(-30d) (RFC §27.5).
func (p *printer) timeOffset(s *ast.TimeOffset) doc {
	if u, ok := s.Duration.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		return cat(text("clock("), p.expr(s.Duration), text(")"))
	}
	return cat(text("clock(+"), p.expr(s.Duration), text(")"))
}

func (p *printer) testCall(c *ast.TestCall) doc {
	d := p.expr(c.Call)
	switch {
	case c.As != nil && c.AsRole != nil:
		d = cat(d, text(".as("), p.ident(c.As), text(", role: "), p.ident(c.AsRole), text(")"))
	case c.As != nil:
		d = cat(d, text(".as("), p.ident(c.As), text(")"))
	}
	return d
}

func (p *printer) thenItem(t ast.ThenItem) doc {
	switch t := t.(type) {
	case *ast.ThenExpr:
		return p.expr(t.X)
	case *ast.ThenNotification:
		d := cat(text("notification("), p.ident(t.Name))
		if t.Args != nil {
			d = cat(d, p.args(t.Args))
		}
		if t.To != nil {
			d = cat(d, text(", to: "), p.expr(t.To))
		}
		return cat(d, text(")"))
	case *ast.ThenError:
		d := cat(text("error("), p.ident(t.Name))
		if t.Args != nil {
			d = cat(d, p.args(t.Args))
		}
		return cat(d, text(")"))
	case *ast.ThenRequest:
		d := cat(text("request("), p.ident(t.System), text("."), p.ident(t.Name))
		if t.Args != nil {
			d = cat(d, p.args(t.Args))
		}
		return cat(d, text(")"))
	case *ast.ThenEvent:
		var d doc = text("event(")
		if t.Target != nil {
			d = cat(d, text("["), p.expr(t.Target), text("]."), p.ident(t.Name))
		} else {
			d = cat(d, p.ident(t.Type), text("."), p.ident(t.Name))
		}
		if t.Args != nil {
			d = cat(d, p.args(t.Args))
		}
		if t.Count != nil {
			d = cat(d, text(", count: "), p.expr(t.Count))
		}
		return cat(d, text(")"))
	case *ast.ThenMatches:
		d := cat(text(t.Word()), p.args(t.Fields))
		if t.Call != nil {
			d = cat(p.testCall(t.Call), text("."), d)
		}
		return d
	}
	panic("format: unexpected test check")
}

// machineMap prints the transitions of a machine: one state per line.
// machineValue prints the states of a machine entry, [a, b]: a "##"
// after the map belongs to no list in it, the map is never joined.
func (p *printer) machineValue(x ast.Expr) doc {
	b, ok := x.(*ast.BracketExpr)
	if !ok || p.hasComments(b.Lbrack, b.Rbrack) {
		return p.expr(x)
	}
	return listOf(p, true, false, "[", b.Lbrack, b.Elems, b.Rbrack, "]", p.expr)
}

func (p *printer) machineMap(m *ast.MapLit, inline bool, line int) doc {
	if m == nil || len(m.Entries) == 0 && !p.hasComments(m.Lbrack, m.Rbrack) {
		return text("[:]")
	}
	if inline && len(m.Entries) > 0 {
		// The line stays one, however wide: its "##" documents it.
		var parts concat
		for i, e := range m.Entries {
			if i > 0 {
				parts = append(parts, text(", "))
			}
			v := p.machineValue(e.Value)
			if b, ok := e.Value.(*ast.BracketExpr); ok && !p.hasComments(b.Lbrack, b.Rbrack) {
				flat := concat{text("[")}
				for j, x := range b.Elems {
					if j > 0 {
						flat = append(flat, text(", "))
					}
					flat = append(flat, p.expr(x))
				}
				v = append(flat, text("]"))
			}
			parts = append(parts, p.expr(e.Key), text(": "), v)
		}
		return flatLine(cat(text("["), parts, text("]")))
	}
	// One state a line, the comments among them where they stand; a "##"
	// after a bracket on a line of its own would document the machine's
	// line if it went there.
	var first doc
	if i := p.firstFrom(m.Lbrack + 1); i >= len(p.comments) || !p.comments[i].Doc || p.line(m.Lbrack) == line {
		first = p.trailing(m.Lbrack + 1)
	}
	// The machine's "##" before its map, at the end of its line
	// (`machine(A,  ##` then the map): after the bracket it stays there.
	if i := p.firstFrom(p.src.LineStart(line)); first == nil && i < len(p.comments) && !p.used[i] && p.comments[i].Doc &&
		p.comments[i].Pos < m.Lbrack && p.line(p.comments[i].Pos) == line && p.line(m.Lbrack) != line {
		p.use(i)
		first = suffix{text: commentText(p.comments[i]), col: p.col(p.comments[i].Pos)}
	}
	l := &lines{p: p, list: true}
	for _, e := range m.Entries {
		l.add(e.Pos(), e.End(), func() doc { return cat(p.expr(e.Key), text(": "), p.machineValue(e.Value), text(",")) })
	}
	l.comments(m.Rbrack)
	end := "]"
	if len(m.Entries) == 0 {
		end = ":]" // an empty map with comments in it
	}
	return cat(text("["), first, l.listDoc(), hardline, text(end))
}
