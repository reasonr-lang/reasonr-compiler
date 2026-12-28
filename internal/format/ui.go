package format

import (
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// UI: apps, screens, layout, primitives, default, texts.

// app prints the annotations of an app (title, language, platforms, auto)
// on the line above it, and its layout.
func (p *printer) app(d *ast.AppDecl) doc {
	var anns []doc
	if d.Title != nil {
		anns = append(anns, cat(text("@title("), p.lit(d.Title), text(")")))
	}
	var items []ast.AppItem
	for _, it := range d.Items {
		switch it := it.(type) {
		case *ast.LanguageItem:
			anns = append(anns, cat(text("@language("), p.ident(it.Name), text(")")))
		case *ast.PlatformsItem:
			var names concat
			for i, id := range it.Names {
				if i > 0 {
					names = append(names, text(", "))
				}
				names = append(names, p.ident(id))
			}
			anns = append(anns, cat(text("@platforms("), names, text(")")))
		default:
			items = append(items, it)
		}
	}
	if d.IsAuto() {
		anns = append(anns, text("@auto"))
	}
	head := cat(p.annLine(anns, d.AnnPos, d.App), text("app"), p.access(d.Access), text(" "), p.ident(d.Name))
	if len(items) == 0 {
		return head
	}
	return cat(head, p.trailing(d.Name.End()), body(p, items, p.appItem))
}

// annLine is annotations on one line above a declaration (its keyword at
// kw), with the comment at the end of their line (annTrailing).
func (p *printer) annLine(anns []doc, annPos, kw source.Pos) doc {
	if len(anns) == 0 {
		return nil
	}
	if annPos.IsValid() && p.line(annPos) < p.line(kw) {
		// A comment inside annotations written over several lines: joined,
		// they would carry it into the declaration's lines, a "##" to
		// another node. They stay as written.
		end := p.src.LineStart(p.line(kw)) - 1
		// The annotations may end on the keyword's line: `A)app`. Their
		// text stays, up to the keyword.
		if strings.TrimSpace(string(p.src.Source()[p.src.Offset(end+1):p.src.Offset(kw)])) != "" {
			end = kw
		}
		if i := p.firstFrom(annPos); i < len(p.comments) && p.comments[i].Pos < end && p.line(p.comments[i].Pos) < p.line(end) {
			for ; i < len(p.comments) && p.comments[i].Pos < end; i++ {
				p.use(i)
			}
			return cat(p.verbatim(annPos, end), hardline)
		}
	}
	trail := p.annTrailing(annPos, kw)
	var d concat
	for i, a := range anns {
		if i > 0 {
			d = append(d, text(" "))
		}
		d = append(d, a)
	}
	// Comments on lines of their own between the annotations and the
	// keyword stay there: moved into the declaration's lines, they would
	// take its "##" with them.
	return cat(d, trail, hardline, p.ownLines(kw))
}

// annTrailing is the comment at the end of the line right above the
// declaration's keyword at kw when its annotations end there: a "##" there
// documents the declaration, and moved into its lines it would document
// another.
func (p *printer) annTrailing(annPos, kw source.Pos) doc {
	if !annPos.IsValid() {
		return nil
	}
	// The last annotation's line: the comment ending it, not one on a
	// line of its own.
	src := p.src.Source()
	for l := p.line(kw) - 1; l >= p.line(annPos); l-- {
		start := p.src.LineStart(l)
		i := p.firstFrom(start)
		if i >= len(p.comments) || p.line(p.comments[i].Pos) != l {
			if strings.TrimSpace(string(src[p.src.Offset(start):p.src.Offset(p.src.LineStart(l+1))])) != "" {
				return nil // an annotation's line without a comment
			}
			continue // a blank line
		}
		if strings.TrimSpace(string(src[p.src.Offset(start):p.src.Offset(p.comments[i].Pos)])) == "" {
			return nil // a comment on a line of its own
		}
		return p.trailing(start)
	}
	return nil
}

func (p *printer) appItem(it ast.AppItem) doc {
	switch it := it.(type) {
	case *ast.DefaultDecl:
		return p.defaultDecl(it)
	case ast.UINode:
		return p.node(it)
	}
	panic("format: unexpected app line")
}

func (p *printer) defaultDecl(d *ast.DefaultDecl) doc {
	out := cat(text("default("), p.typ(d.Type), text(", "), p.ident(d.Prim))
	if d.Args != nil {
		out = cat(out, p.args(d.Args))
	}
	return cat(out, text(")"))
}

// uiAnns are the annotations of a screen or a section: the title, the icon, @exported.
func (p *printer) uiAnns(title *ast.BasicLit, icon *ast.Ident, exported source.Pos) []doc {
	var anns []doc
	if title != nil {
		anns = append(anns, cat(text("@title("), p.lit(title), text(")")))
	}
	if icon != nil {
		anns = append(anns, cat(text("@icon("), p.ident(icon), text(")")))
	}
	if exported.IsValid() {
		anns = append(anns, text("@exported"))
	}
	return anns
}

// imported prints " = Context.Screen(args)" of an ACL's screen or section.
func (p *printer) imported(im *ast.Import) doc {
	var d concat
	d = append(d, text(" = "))
	for i, id := range im.Path {
		if i > 0 {
			d = append(d, text("."))
		}
		d = append(d, p.ident(id))
	}
	if im.Args != nil {
		d = append(d, p.args(im.Args))
	}
	return d
}

func (p *printer) screen(d *ast.ScreenDecl) doc {
	anns := p.uiAnns(d.Title, d.Icon, d.Exported)
	head := cat(p.annLine(anns, d.AnnPos, d.Screen), text("screen "), p.ident(d.Name))
	end := d.Name.End()
	if d.Params != nil {
		head = cat(head, p.params(d.Params))
		end = d.Params.End()
	}
	if d.Import != nil {
		return cat(head, p.imported(d.Import), p.trailing(d.Import.End()))
	}
	if d.In != nil {
		head = cat(head, text(" in "), p.ident(d.In))
		end = d.In.End()
		if d.InArgs != nil {
			head = cat(head, p.args(d.InArgs))
			end = d.InArgs.End()
		}
	}
	if t := d.Template; t != nil {
		// screen Rides = ListPage(Ride.Board, card: RidePage) (plan 0060)
		var first doc
		if t.Binding != nil {
			first = p.binding(t.Binding)
		}
		head = cat(head, text(" = "), p.ident(t.Name), p.props(first, t.Args, t.Label, t.Cond, t.Children))
		end = headerEnd(t.Name, t.Rparen)
	}
	return cat(head, p.trailing(end), p.nodes(d.Nodes))
}

// pattern prints a pattern or a page template (plan 0060): its parameters
// with their kinds, then its lines.
func (p *printer) pattern(d *ast.PatternDecl) doc {
	kw := "pattern "
	if d.Template {
		kw = "template "
	}
	head := cat(text(kw), p.ident(d.Name))
	end := d.Name.End()
	if d.Params != nil {
		head = cat(head, list(p, "(", d.Params.Lparen, d.Params.List, d.Params.Rparen, ")", func(prm *ast.Param) doc {
			return cat(p.ident(prm.Name), text(" "), p.typ(prm.Type))
		}))
		end = d.Params.End()
	}
	return cat(head, p.trailing(end), p.nodes(d.Nodes))
}

// nodes prints the children of a node: the transitions are its properties, not lines.
func (p *printer) nodes(list []ast.UINode) doc {
	var lines []ast.UINode
	for _, n := range list {
		if _, ok := n.(*ast.OnNode); !ok {
			lines = append(lines, n)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return body(p, lines, p.node)
}

// props prints the parentheses of a node: the binding or the primitive
// first, then the arguments, the label, the condition and the transitions.
func (p *printer) props(first doc, args *ast.ArgList, label *ast.BasicLit, cond ast.Expr, children []ast.UINode) doc {
	var parts []doc
	if first != nil {
		parts = append(parts, first)
	}
	if args != nil {
		for _, a := range args.Args {
			if a.Name == nil {
				parts = append(parts, p.expr(a.Value))
			} else {
				parts = append(parts, cat(p.ident(a.Name), text(": "), p.expr(a.Value)))
			}
		}
	}
	if label != nil {
		parts = append(parts, cat(text("label: "), p.lit(label)))
	}
	if cond != nil {
		parts = append(parts, cat(text("visible: "), p.expr(cond)))
	}
	for _, c := range children {
		on, ok := c.(*ast.OnNode)
		if !ok {
			continue
		}
		ev := on.Event.Name
		name := "on" + strings.ToUpper(ev[:1]) + ev[1:]
		var to doc = text("back")
		if !on.IsBack() {
			to = p.ident(on.Screen)
			if on.Args != nil {
				to = cat(to, p.args(on.Args))
			}
		}
		parts = append(parts, cat(text(name+": "), to))
	}
	if len(parts) == 0 {
		return nil
	}
	var joined concat
	for i, d := range parts {
		if i > 0 {
			joined = append(joined, text(","), spaceline)
		}
		joined = append(joined, d)
	}
	return grp(text("("), indent(softline, joined, &ifBreak{brk: text(",")}), softline, text(")"))
}

// headerEnd is the end of a layout line: its trailing comment follows the
// properties, which may span lines.
func headerEnd(name *ast.Ident, rparen source.Pos) source.Pos {
	if rparen.IsValid() {
		return rparen + 1
	}
	return name.End()
}

// node prints a layout line and its children.
func (p *printer) node(n ast.UINode) doc {
	switch n := n.(type) {
	case *ast.PrimNode:
		var first doc
		if n.Binding != nil {
			first = p.binding(n.Binding)
		}
		d := cat(hintLine(p, n.Hint), p.ident(n.Name), p.props(first, n.Args, n.Label, n.Cond, n.Children))
		return cat(d, p.trailing(headerEnd(n.Name, n.Rparen)), p.nodes(n.Children))
	case *ast.FieldNode:
		var first doc
		if n.Prim != nil {
			first = p.ident(n.Prim)
			if n.PrimArgs != nil {
				first = cat(first, p.args(n.PrimArgs))
			}
		}
		d := cat(hintLine(p, n.Hint), p.ident(n.Name), p.props(first, nil, n.Label, n.Cond, n.Children))
		return cat(d, p.trailing(headerEnd(n.Name, n.Rparen)), p.nodes(n.Children))
	case *ast.SlotNode:
		return cat(text("slot "), p.ident(n.Name), p.trailing(n.Name.End()), p.nodes(n.Children))
	}
	panic("format: unexpected layout line")
}

func (p *printer) binding(b *ast.Binding) doc {
	var d doc
	if b.Target != nil {
		d = cat(listNoComma(p, "[", b.Target.Lbrack, b.Target.Elems, b.Target.Rbrack, "]", p.expr), text("."), p.ident(b.Method))
	} else {
		d = p.ident(b.Type)
		if b.Method != nil {
			d = cat(d, text("."), p.ident(b.Method))
		}
	}
	if b.Args != nil {
		d = cat(d, p.args(b.Args))
	}
	return d
}

// ---------------------------------------------------------------------------
// Primitives

func (p *printer) primitive(d *ast.PrimitiveDecl) doc {
	head := cat(text("primitive "), p.ident(d.Name))
	end := d.Name.End()
	if l := d.TypeParams; l != nil {
		// "<" is no bracket the lines join in: the parameters stay on one line.
		ps := concat{text("<")}
		for i, tp := range l.List {
			if i > 0 {
				ps = append(ps, text(", "))
			}
			ps = append(ps, p.ident(tp.Name))
			if tp.Constraint != nil {
				ps = append(ps, text(" "), p.ident(tp.Constraint))
			}
		}
		head = cat(head, append(ps, text(">")))
		end = l.End()
	}
	if l := d.Params; l != nil {
		head = cat(head, list(p, "(", l.Lparen, l.List, l.Rparen, ")", p.primParam))
		end = l.End()
	}
	if len(d.Items) == 0 {
		return head
	}
	return cat(head, p.trailing(end), body(p, d.Items, p.primItem))
}

func (p *printer) primParam(pp *ast.PrimParam) doc {
	d := p.ident(pp.Name)
	if pp.Background.IsValid() {
		d = cat(text("@background "), d)
	}
	if pp.Query != nil {
		d = cat(d, p.params(pp.Query))
	}
	if pp.IsCommand() {
		d = cat(d, text(" command"))
	} else {
		d = cat(d, text(" "), p.typ(pp.Type))
	}
	switch {
	case pp.IsAuto():
		d = cat(d, text(" = auto"))
	case pp.Default != nil:
		d = cat(d, text(" = "), p.expr(pp.Default))
	}
	return d
}

func (p *printer) primItem(it ast.PrimItem) doc {
	switch it := it.(type) {
	case *ast.BindsItem:
		return cat(text("binds("), bindWhat(p, it.Kind, it.Type), text(")"))
	case *ast.PartItem:
		var d doc = text("children")
		if !it.Children {
			d = cat(text("part "), p.ident(it.Name))
		}
		if it.BindsPos.IsValid() {
			d = cat(d, text("("), bindWhat(p, it.Kind, it.Type), text(")"))
		}
		return d
	case *ast.PrimEvent:
		d := cat(text("event "), p.ident(it.Name))
		if it.Params != nil {
			d = cat(d, p.params(it.Params))
		}
		return d
	}
	panic("format: unexpected primitive line")
}

// bindWhat prints what a primitive or a part binds: a kind word, a type, or both.
func bindWhat(p *printer, kind string, t ast.TypeExpr) doc {
	switch {
	case kind != "" && t != nil:
		return cat(text(kind+" "), p.typ(t))
	case kind != "":
		return text(kind)
	case t != nil:
		return p.typ(t)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Texts

func (p *printer) texts(d *ast.TextsDecl) doc {
	return cat(text("texts "), p.ident(d.Lang), p.trailing(d.Lang.End()), body(p, d.Entries, func(e *ast.TextEntry) doc {
		return cat(text(e.Key.String()+" "), p.expr(e.Value))
	}))
}

// hintLine is a layout line's @hint("…") on the line above it (plan 0059).
func hintLine(p *printer, h *ast.BasicLit) doc {
	if h == nil {
		return nil
	}
	return cat(text("@hint("), p.lit(h), text(")"), hardline)
}

// tour prints a tour (plan 0059): its title, its trigger and its steps.
func (p *printer) tour(d *ast.TourDecl) doc {
	var anns []doc
	if d.Title != nil {
		anns = append(anns, cat(text("@title("), p.lit(d.Title), text(")")))
	}
	if d.Demo != nil {
		anns = append(anns, cat(text("@demo("), p.lit(d.Demo), text(")")))
	}
	head := cat(p.annLine(anns, d.AnnPos, d.Tour), text("tour "), p.ident(d.Name))
	end := d.Name.End()
	if d.Access != nil {
		head = cat(head, listNoComma(p, "(", d.Access.Lparen, d.Access.Names, d.Access.Rparen, ")", p.ident))
		end = d.Access.End()
	}
	if d.App != nil {
		head = cat(head, text(" in "), p.ident(d.App))
		end = d.App.End()
	}
	// The header's comment before its lines take the comments up to theirs.
	tr := p.trailing(end)
	l := &lines{p: p}
	if d.WhenPos.IsValid() {
		whenEnd := d.WhenPos + source.Pos(len("when first visit"))
		var w doc = text("when first visit")
		if d.Feature != nil {
			whenEnd, w = d.Feature.End(), cat(text("when feature "), p.ident(d.Feature))
		}
		l.add(d.WhenPos, whenEnd, func() doc { return w })
	}
	for _, s := range d.Steps {
		l.add(s.Pos(), s.End(), func() doc {
			line := cat(text("step "), p.ident(s.Screen))
			if s.At != nil {
				line = cat(line, text(" at "), p.expr(s.At))
			}
			if s.Label != nil {
				line = cat(line, text(" label: "), p.lit(s.Label))
			}
			if s.Do() {
				line = cat(line, text(" do"))
			}
			if s.Text != nil {
				line = cat(line, text(" "), p.lit(s.Text), p.trailing(s.Text.End()))
			}
			if s.Then != nil {
				line = cat(line, indent(hardline, text("then "), p.lit(s.Then)))
			}
			return line
		})
	}
	l.comments(d.EndPos)
	return cat(head, tr, l.listDoc())
}

// sectionDecl prints a section (compiler plan 0066): its annotations, its
// parameters, the query its title reads and its frame, or an ACL's import.
func (p *printer) sectionDecl(d *ast.SectionDecl) doc {
	anns := p.uiAnns(nil, d.Icon, d.Exported)
	if d.Title != nil {
		anns = append([]doc{cat(text("@title("), p.expr(d.Title), text(")"))}, anns...)
	}
	head := cat(p.annLine(anns, d.AnnPos, d.Section), text("section "), p.ident(d.Name))
	end := d.Name.End()
	if d.Params != nil {
		head = cat(head, p.params(d.Params))
		end = d.Params.End()
	}
	if d.Import != nil {
		return cat(head, p.imported(d.Import), p.trailing(d.Import.End()))
	}
	if d.Reads != nil {
		head = cat(head, text(" reads "), p.binding(d.Reads))
		end = d.Reads.End()
	}
	if f := d.Frame; f != nil {
		head = cat(head, text(" = "), p.ident(f.Name))
		end = f.Name.End()
		if f.Args != nil {
			head = cat(head, p.props(nil, f.Args, nil, nil, nil))
			end = headerEnd(f.Name, f.Rparen)
		}
	}
	return cat(head, p.trailing(end))
}
