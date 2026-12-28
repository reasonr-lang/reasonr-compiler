package format

import (
	"bytes"
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/parser"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
	"strings"
	"unicode"
)

func (p *printer) ident(x *ast.Ident) doc { return text(x.Name) }

func (p *printer) lit(x *ast.BasicLit) doc { return text(x.Raw) }

// raw returns the source text [from, to) unchanged.
func (p *printer) raw(from, to source.Pos) doc {
	return text(p.src.Source()[p.src.Offset(from):p.src.Offset(to)])
}

// verbatim is the source text [from, to) as it stands, its lines too.
func (p *printer) verbatim(from, to source.Pos) doc {
	var d concat
	for i, l := range strings.Split(string(p.src.Source()[p.src.Offset(from):p.src.Offset(to)]), "\n") {
		if i > 0 {
			d = append(d, rawBreak{})
		}
		d = append(d, text(strings.TrimRight(l, " \t\r")))
	}
	return d
}

func (p *printer) expr(x ast.Expr) doc {
	switch x := x.(type) {
	case *ast.Ident:
		return p.ident(x)
	case *ast.BasicLit:
		return p.lit(x)
	case *ast.InterpString:
		// The string prints as is: escapes and expressions inside braces stay
		// as the author wrote them.
		return p.raw(x.Pos(), x.End())
	case *ast.ParenExpr:
		return listNoComma(p, "(", x.Lparen, []ast.Expr{x.X}, x.Rparen, ")", p.expr)
	case *ast.OptionalExpr:
		// A search before "?" stays on one line: the parser reads nothing
		// after its methods on lines of their own (operand).
		if endsOptional(x.X) {
			return cat(p.operand(x.X), text(" ?")) // `??` is another token
		}
		return cat(p.operand(x.X), text("?"))
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return cat(text("!"), p.expr(x.X))
		}
		return cat(text("-"), p.expr(x.X))
	case *ast.BinaryExpr:
		return cat(p.operand(x.X), text(" "+x.Op.String()+" "), p.expr(x.Y))
	case *ast.IsNoneExpr:
		if x.Not {
			return cat(p.operand(x.X), text(" != none"))
		}
		return cat(p.operand(x.X), text(" == none"))
	case *ast.InExpr:
		if x.Not {
			return cat(p.operand(x.X), text(" !in "), p.expr(x.Y))
		}
		return cat(p.operand(x.X), text(" in "), p.expr(x.Y))
	case *ast.SelectorExpr:
		dot := "."
		if x.Safe {
			dot = "?."
		}
		if _, ok := x.X.(*ast.OptionalExpr); ok {
			dot = " " + dot // `a? .b`: "?." and "??" are other tokens
		}
		if b, ok := x.X.(*ast.BracketExpr); ok && !x.Safe && parser.IsClause(x.Sel.Name) && len(b.Elems) == 1 && readsAsSearch(b.Elems[0]) {
			// [A,].where(…) is a list's method; without its comma it would
			// read as a search of A, [A.e,] as one of A's event e.
			return cat(text("["), p.expr(b.Elems[0]), text(",]"), text(dot), p.ident(x.Sel))
		}
		return cat(p.expr(x.X), text(dot), p.ident(x.Sel))
	case *ast.CallExpr:
		return cat(p.expr(x.Fun), p.args(x.Args))
	case *ast.BracketExpr:
		return list(p, "[", x.Lbrack, x.Elems, x.Rbrack, "]", p.expr)
	case *ast.MapLit:
		if len(x.Entries) == 0 {
			if p.hasComments(x.Lbrack, x.Rbrack) || p.line(x.Lbrack) != p.line(x.Rbrack) && p.docAfter(x.Rbrack) {
				return cat(text("["), p.trailing(x.Lbrack+1), p.listComments(x.Rbrack), hardline, text(":]"))
			}
			return text("[:]")
		}
		return list(p, "[", x.Lbrack, x.Entries, x.Rbrack, "]", func(e *ast.MapEntry) doc {
			return cat(p.expr(e.Key), text(": "), p.expr(e.Value))
		})
	case *ast.SearchExpr:
		return p.search(x)
	case *ast.NewIDExpr:
		if x.Type == nil {
			return text("new")
		}
		return text("new " + x.Type.String())
	case *ast.AllExpr:
		return cat(text("all "), p.ident(x.Type))
	}
	panic("format: unexpected expression")
}

func (p *printer) args(l *ast.ArgList) doc {
	return list(p, "(", l.Lparen, l.Args, l.Rparen, ")", func(a *ast.Arg) doc {
		if a.Name == nil {
			return p.expr(a.Value)
		}
		return cat(p.ident(a.Name), text(": "), p.expr(a.Value))
	})
}

// list prints elements in brackets. If the list does not fit on a line or
// has comments inside, every element goes on its own line with a trailing
// comma, and the closing bracket goes on a separate line.
//
// A "##" documentation comment at the end of a line belongs to the
// declaration starting on that line, so the formatter does not move it
// between lines: a comment on the line of the opening bracket stays there,
// and a list with "##" on the line of the closing bracket stays broken.
func list[T ast.Node](p *printer, open string, lpos source.Pos, items []T, rpos source.Pos, close string, f func(T) doc) doc {
	return listOf(p, true, true, open, lpos, items, rpos, close, f)
}

// listNoComma is like list but without a comma after the last element where
// the grammar does not allow one: index keys, the target of a view action.
func listNoComma[T ast.Node](p *printer, open string, lpos source.Pos, items []T, rpos source.Pos, close string, f func(T) doc) doc {
	return listOf(p, false, true, open, lpos, items, rpos, close, f)
}

// markArgs prints the arguments of an annotation: "##" after them belongs
// to the annotated declaration on the next lines, not to the list.
func (p *printer) markArgs(l *ast.ArgList) doc {
	if l == nil {
		return nil // an annotation without parentheses: @cache
	}
	return listOf(p, true, false, "(", l.Lparen, l.Args, l.Rparen, ")", func(a *ast.Arg) doc {
		if a.Name == nil {
			return p.expr(a.Value)
		}
		return cat(p.ident(a.Name), text(": "), p.expr(a.Value))
	})
}

func listOf[T ast.Node](p *printer, comma, keepDoc bool, open string, lpos source.Pos, items []T, rpos source.Pos, close string, f func(T) doc) doc {
	sep := func(i int) doc {
		if comma || i < len(items)-1 {
			return text(",")
		}
		return nil
	}
	if p.hasComments(lpos, rpos) || keepDoc && p.line(lpos) != p.line(rpos) && p.docAfter(rpos) {
		first := p.trailing(lpos + 1)
		// "##" right after the list documents the declaration it heads or
		// annotates: it stays after the closing bracket, not its last
		// element.
		var after doc
		held := -1
		if !keepDoc && p.docAfter(rpos) {
			held = p.firstFrom(rpos)
			p.used[held] = true
		}
		l := &lines{p: p, list: true}
		for i, it := range items {
			l.add(it.Pos(), it.End(), func() doc { return cat(f(it), sep(i)) })
		}
		l.comments(rpos)
		if held >= 0 {
			p.used[held] = false
			after = p.trailing(rpos)
		}
		return cat(text(open), first, l.listDoc(), hardline, text(close), after)
	}
	if len(items) == 0 {
		return text(open + close)
	}
	var parts concat
	for i, it := range items {
		if i > 0 {
			parts = append(parts, text(","), spaceline)
		}
		parts = append(parts, f(it))
	}
	if keepDoc && p.docAfter(rpos) {
		// A one-line list with "##" right after it: broken for its width,
		// the comment would land on the closing line and document nothing.
		// Nor do the lists inside it break: the comment would move off the
		// line it documents, and the next formatting would break it again
		// another way.
		flat := concat{text(open)}
		for i, it := range items {
			if i > 0 {
				flat = append(flat, text(", "))
			}
			flat = append(flat, f(it))
		}
		return flatLine(append(flat, text(close)))
	}
	var last doc
	if comma {
		last = &ifBreak{brk: text(",")}
	}
	return grp(text(open), indent(softline, parts, last), softline, text(close))
}

// listDoc is the indented lines of a broken list, without blank lines.
func (l *lines) listDoc() doc {
	if len(l.out) == 0 {
		return nil
	}
	for i := range l.out {
		l.out[i].blank = false
	}
	return indent(hardline, l.doc())
}

// listComments is the comments up to position to as lines of a broken list.
func (p *printer) listComments(to source.Pos) doc {
	l := &lines{p: p}
	l.comments(to)
	return l.listDoc()
}

// docAfter reports whether "##" follows pos on the same line.
func (p *printer) docAfter(pos source.Pos) bool {
	i := p.firstFrom(pos)
	if i >= len(p.comments) || p.used[i] && p.held != i+1 || !p.comments[i].Doc || p.line(p.comments[i].Pos) != p.line(pos) {
		return false
	}
	// The "##" is this line's declaration's only when nothing begins between
	// the bracket and it: `))index A()  ##` documents the index. What stands
	// in brackets opened after it continues the expression: `](0)  ##`.
	src := p.src.Source()
	depth := 0
	for _, c := range codeBytes(src[p.src.Offset(pos)+1 : p.src.Offset(p.comments[i].Pos)]) {
		switch {
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth == 0 {
				// `)))  ##`: the outermost list that closes there keeps the
				// comment on its line, not each list inside it.
				return false
			}
			depth--
		case depth == 0 && !strings.ContainsRune(" \t\r,", rune(c)):
			return false
		}
	}
	if depth > 0 {
		return false // `)((0  ##`: the comment is inside the brackets opened after it
	}
	// Nor is it when the expression goes on on the next line, `)  ##` then
	// `()`: it lies inside the expression, and moves out of it.
	rest := src[p.src.Offset(p.comments[i].End):]
	for len(rest) > 0 {
		switch c := rest[0]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			rest = rest[1:]
		case c == '#':
			if j := bytes.IndexByte(rest, '\n'); j >= 0 {
				rest = rest[j:]
			} else {
				rest = nil
			}
		default:
			// `?(`, `?.`, an operator, a closing bracket or a comma: it goes on.
			return !strings.ContainsRune("([.?)],%*/+-&|=<>", rune(c))
		}
	}
	return true
}

// endsOptional reports whether x's text ends with its own "?".
func endsOptional(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.OptionalExpr:
		return true
	case *ast.UnaryExpr:
		return endsOptional(x.X)
	case *ast.BinaryExpr:
		return endsOptional(x.Y)
	case *ast.InExpr:
		return endsOptional(x.Y)
	}
	return false
}

// operand prints the left operand of an operator: a search there stays on
// one line, since the methods on lines of their own end the expression (the
// parser reads no operator after them).
func (p *printer) operand(x ast.Expr) doc {
	switch x := x.(type) {
	case *ast.SearchExpr:
		return p.searchDoc(x, true)
	// What ends the operand stands before the operator too:
	// `[0] % [A].where(0) % 0`.
	case *ast.BinaryExpr:
		return cat(p.operand(x.X), text(" "+x.Op.String()+" "), p.operand(x.Y))
	case *ast.InExpr:
		if x.Not {
			return cat(p.operand(x.X), text(" !in "), p.operand(x.Y))
		}
		return cat(p.operand(x.X), text(" in "), p.operand(x.Y))
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return cat(text("!"), p.operand(x.X))
		}
		return cat(text("-"), p.operand(x.X))
	}
	return p.expr(x)
}

// search prints a search: [Type] and its chain of methods, each on its own
// line under the source.
func (p *printer) search(s *ast.SearchExpr) doc { return p.searchDoc(s, false) }

// searchDoc prints a search, its methods on lines of their own or, inline,
// after the source.
func (p *printer) searchDoc(s *ast.SearchExpr, inline bool) doc {
	type method struct {
		pos, end source.Pos
		d        func() doc
	}
	var ms []method
	call := func(name string, x ast.Expr) func() doc {
		return func() doc { return cat(text("."+name+"("), p.expr(x), text(")")) }
	}
	if s.Where != nil {
		ms = append(ms, method{s.WherePos, p.closeAfter(s.Where.End()), call("where", s.Where)})
	}
	if s.Filter != nil {
		ms = append(ms, method{s.FilterPos, s.Filter.Rparen, func() doc { return cat(text(".filter"), p.args(s.Filter)) }})
	}
	if s.Group != nil {
		ms = append(ms, method{s.GroupPos, s.Group.Rparen, func() doc { return cat(text(".group"), p.args(s.Group)) }})
	}
	if s.Having != nil {
		ms = append(ms, method{s.HavingPos, p.closeAfter(s.Having.End()), call("having", s.Having)})
	}
	if len(s.Sort) > 0 {
		ms = append(ms, method{s.SortPos, s.Sort[len(s.Sort)-1].End(), func() doc {
			var parts concat
			for i, k := range s.Sort {
				if i > 0 {
					parts = append(parts, text(", "))
				}
				parts = append(parts, p.sortKey(k))
			}
			return cat(text(".sort("), parts, text(")"))
		}})
	}
	if s.Page != nil {
		ms = append(ms, method{s.PagePos, p.closeAfter(s.Page.End()), call("page", s.Page)})
	}
	if s.Limit != nil {
		ms = append(ms, method{s.LimitPos, p.closeAfter(s.Limit.End()), call("limit", s.Limit)})
	}
	if s.Totals != nil {
		ms = append(ms, method{s.TotalsPos, s.Totals.End() + 1, call("totals", s.Totals)})
	}
	if s.Select != nil {
		ms = append(ms, method{s.SelectPos, p.closeAfter(s.Select.End()), call("select", s.Select)})
	}
	src := []*ast.Ident{s.Type}
	name := p.ident
	if s.Event != nil {
		// [Type.event]: one name in the brackets (plan 0047).
		src = []*ast.Ident{{NamePos: s.Type.NamePos, Name: s.Type.Name + "." + s.Event.Name}}
	}
	if inline {
		parts := concat{listNoComma(p, "[", s.Lbrack, src, s.Rbrack, "]", name)}
		for _, m := range ms {
			parts = append(parts, m.d())
		}
		return parts
	}
	// Not a comment after a method on the line: `[A].where(  # …`.
	head := cat(listNoComma(p, "[", s.Lbrack, src, s.Rbrack, "]", name), p.trailingAfter(s.Rbrack+1))
	l := &lines{p: p}
	for _, m := range ms {
		l.add(m.pos, m.end, m.d)
	}
	if len(ms) > 0 {
		l.tail(p.col(ms[0].pos), ms[len(ms)-1].end)
	}
	return cat(head, indent(hardline, l.doc()))
}

// closeAfter is the position after the ")" that closes a method's
// argument ending at pos, past spaces, line breaks and comments; pos
// without one.
func (p *printer) closeAfter(pos source.Pos) source.Pos {
	src := p.src.Source()
	for off := p.src.Offset(pos); off < len(src); off++ {
		switch src[off] {
		case ' ', '\t', '\r', '\n':
		case '#':
			for off < len(src) && src[off] != '\n' {
				off++
			}
		case ')':
			return pos + source.Pos(off-p.src.Offset(pos)) + 1
		default:
			return pos
		}
	}
	return pos
}

func (p *printer) typ(t ast.TypeExpr) doc { return text(ast.TypeString(t)) }

// isTypeName reports whether x is a name that starts with an upper case
// letter: [Name] before a dot starts a search.
// readsAsSearch reports whether [x] before a search's method reads as a
// search: of a type, [A], or of a type's event, [A.e].
func readsAsSearch(x ast.Expr) bool {
	if sel, ok := x.(*ast.SelectorExpr); ok && !sel.Safe {
		return isTypeName(sel.X)
	}
	return isTypeName(x)
}

func isTypeName(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name != "" && unicode.IsUpper([]rune(id.Name)[0])
}
