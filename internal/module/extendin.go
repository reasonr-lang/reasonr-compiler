package module

import (
	"strings"
	"unicode"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// BaseSuffix ends the name of the private copy of a public command an
// extension adds to (plan 0068): Reject's body is reject$base, which the
// command calls after the extension's own lines.
const BaseSuffix = "$base"

// BaseCommand is the name of the private copy of a public command's body.
func BaseCommand(name string) string {
	r := []rune(name)
	if len(r) > 0 {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r) + BaseSuffix
}

// InQuery is an extension's addition to a base's list (in Board(…), plan
// 0068): its conditions, orders and columns. The query of the program is
// the base's with the parameters and orders added; lowering adds the
// conditions and the columns to its search (ir.QueryExt).
type InQuery struct {
	Decl *ast.InDecl
	// Type is the extended type's full declaration (the copy in Decls).
	Type *ast.EntityDecl
	// Query is the base query's copy with the parameters and the orders.
	Query *ast.QueryDecl
	// Base is the number of the base query's own parameters.
	Base int
	// Row is the name of the rows' value type, as the query writes it.
	Row string
	// Orders are the orders the addition brings, in order; Indexes the
	// name of the index the compiler adds for each.
	Orders  []string
	Indexes []string
	// Search holds the conditions as a search's of the type: the checks
	// parse it as they parse a search, lowering reads them from it.
	Search *ast.SearchExpr
}

// in adds an extension's addition to the base's public command or query
// named like it (plan 0068).
func (mg *merger) in(t *extType, m *ast.InDecl) {
	name := m.Name.Name
	b := t.base[name]
	key := mg.p.key(t.decl, t.name.Name) + "\x00" + name
	switch {
	case b == nil:
		mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it has no such public command or query")
		return
	case mg.ins[key] != nil:
		mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "the extension adds to it once").Note(rangeOf(mg.ins[key].Name), "the other addition")
		return
	}
	for _, p := range m.Params.List {
		if _, opt := p.Type.(*ast.OptionalType); !opt && p.Default == nil {
			mg.bag.Add(diag.E1017, rangeOf(p.Name), p.Name.Name, name)
		}
	}
	var baseParams *ast.ParamList
	switch b := b.(type) {
	case *ast.CommandDecl:
		baseParams = b.Params
	case *ast.QueryDecl:
		baseParams = b.Params
	}
	if baseParams != nil {
		for _, p := range m.Params.List {
			for _, bp := range baseParams.List {
				if bp.Name.Name == p.Name.Name {
					mg.bag.Add(diag.E1003, rangeOf(p.Name), p.Name.Name).Note(rangeOf(bp.Name), noteHere)
				}
			}
		}
	}
	if mg.ins == nil {
		mg.ins = map[string]*ast.InDecl{}
	}
	mg.ins[key] = m
	switch b := b.(type) {
	case *ast.CommandDecl:
		if !isPublic(name) {
			mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it is private: an extension adds to a public command")
			return
		}
		if m.IsQuery() {
			mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it is a command: add statements, not .where or .select")
			return
		}
		if b.Prepares != nil || BeginsWithPrepare(b) {
			mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it begins with prepare, which reads before its unit of work")
			return
		}
		mg.inCommand(t, m, b)
	case *ast.QueryDecl:
		if !isPublic(name) {
			mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it is private: an extension adds to a public query")
			return
		}
		if !m.IsQuery() {
			mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it is a query: add .where and .select lines")
			return
		}
		mg.inQuery(t, m, b)
	default:
		mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, name, "it is not a public command or query")
	}
}

// inCommand makes the command run the extension's lines first: the base's
// body becomes a private command <name>$base, and the command, with the
// base's annotations and access, the base's parameters and the added ones,
// runs the extension's lines and then calls it — a return before skips the
// base's body.
func (mg *merger) inCommand(t *extType, m *ast.InDecl, b *ast.CommandDecl) {
	raw := BaseCopy(b)
	w := *b
	w.Params = &ast.ParamList{Lparen: b.Params.Lparen, Rparen: b.Params.Rparen,
		List: append(append([]*ast.Param(nil), b.Params.List...), m.Params.List...)}
	mg.p.addedParams(m.Params)
	at := m.Body.End()
	call := &ast.CallExpr{Fun: &ast.Ident{NamePos: at, Name: raw.Name.Name}, Args: &ast.ArgList{Lparen: at, Rparen: at}}
	for _, p := range b.Params.List {
		call.Args.Args = append(call.Args.Args, &ast.Arg{Name: &ast.Ident{NamePos: at, Name: p.Name.Name}, Colon: at,
			Value: &ast.Ident{NamePos: at, Name: p.Name.Name}})
	}
	w.Body = &ast.Block{Start: m.Body.Start, EndPos: m.Body.EndPos,
		List: append(append([]ast.Stmt(nil), m.Body.List...), &ast.ExprStmt{X: call})}
	for i, x := range *t.members {
		if x == ast.Member(b) {
			(*t.members)[i] = &w
		}
	}
	*t.members = append(*t.members, raw)
	mg.p.Wraps = append(mg.p.Wraps, mg.p.key(t.decl, t.name.Name)+"."+b.Name.Name)
}

// addedParams records the parameters an addition gives a base's method:
// a form that lists its inputs gets theirs too (AddedParams).
func (p *Program) addedParams(l *ast.ParamList) {
	if p.AddedParams == nil {
		p.AddedParams = map[ast.Node]bool{}
	}
	for _, x := range l.List {
		p.AddedParams[x] = true
	}
}

// BeginsWithPrepare tells whether a command's body begins with prepare. A
// package's declaration has no body: @prepares says it (Prepares).
func BeginsWithPrepare(c *ast.CommandDecl) bool {
	if c.Body == nil || len(c.Body.List) == 0 {
		return false
	}
	_, ok := c.Body.List[0].(*ast.PrepareStmt)
	return ok
}

// BaseCopy is a public command's body as a private command <name>$base:
// what an extension's addition calls after its own lines. A package holds
// one for every public command, so an extension built against it links
// the same program as one built with the sources (plan 0068).
func BaseCopy(b *ast.CommandDecl) *ast.CommandDecl {
	raw := *b
	raw.Name = &ast.Ident{NamePos: b.Name.NamePos, Name: BaseCommand(b.Name.Name)}
	raw.Access, raw.When, raw.Create, raw.Doc, raw.MCP, raw.Title, raw.Was, raw.SLO, raw.Rarely = nil, nil, source.NoPos, nil, nil, nil, nil, nil, nil
	return &raw
}

// inQuery adds the parameters and the orders to the base's list, the
// columns to its rows and, for each order, the index the compiler builds
// for it; the conditions and the columns go into the search in lowering.
func (mg *merger) inQuery(t *extType, m *ast.InDecl, b *ast.QueryDecl) {
	row, ok := listRow(b.Result)
	if !ok {
		mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, m.Name.Name, "it is not a list: it returns no page<Row> or list<Row>")
		return
	}
	if m.Sorts != nil && b.Sorts == nil {
		mg.bag.Add(diag.E1016, rangeOf(m.Sorts.Name), t.name.Name, m.Name.Name, "it has no @sorts: its order is fixed, so there is none to add to")
		return
	}
	q := *b
	q.Params = &ast.ParamList{Lparen: b.Params.Lparen, Rparen: b.Params.Rparen,
		List: append(append([]*ast.Param(nil), b.Params.List...), m.Params.List...)}
	mg.p.addedParams(m.Params)
	iq := &InQuery{Decl: m, Type: t.decl.(*ast.EntityDecl), Query: &q, Base: len(b.Params.List), Row: row,
		Search: &ast.SearchExpr{Lbrack: m.In, Type: &ast.Ident{NamePos: m.Name.NamePos, Name: t.name.Name}, Rbrack: m.In,
			WherePos: m.WherePos, Where: m.Where, EndPos: m.EndPos}}
	if m.Sorts != nil {
		s := *b.Sorts
		s.Sorts = append(append([]*ast.SortOption(nil), b.Sorts.Sorts...), m.Sorts.Sorts...)
		q.Sorts = &s
		for _, o := range m.Sorts.Sorts {
			for _, bo := range b.Sorts.Sorts {
				if bo.Name.Name == o.Name.Name {
					mg.bag.Add(diag.E1003, rangeOf(o.Name), o.Name.Name).Note(rangeOf(bo.Name), noteHere)
				}
			}
			iq.Orders = append(iq.Orders, o.Name.Name)
			ix := mg.orderIndex(t, b, m, o)
			if ix != nil {
				*t.members = append(*t.members, ix)
				mg.p.origin[ix] = true
				iq.Indexes = append(iq.Indexes, ix.Name.Name)
			} else {
				iq.Indexes = append(iq.Indexes, "")
			}
		}
	}
	for i, x := range *t.members {
		if x == ast.Member(b) {
			(*t.members)[i] = &q
		}
	}
	if len(m.Select) > 0 {
		mg.addColumns(t, m, row)
	}
	mg.p.InQueries = append(mg.p.InQueries, iq)
}

// listRow is the row type of a list: X of page<X> or list<X>.
func listRow(t ast.TypeExpr) (string, bool) {
	g, ok := t.(*ast.GenericType)
	if !ok || (g.Name.Name != "page" && g.Name.Name != "list") || len(g.Args) != 1 {
		return "", false
	}
	n, ok := g.Args[0].(*ast.NamedType)
	if !ok || len(n.Path) == 0 {
		return "", false
	}
	var parts []string
	for _, id := range n.Path {
		parts = append(parts, id.Name)
	}
	return strings.Join(parts, "."), true
}

// addColumns adds the selected fields to the rows' value type, each
// optional: the base's rows do not set them.
func (mg *merger) addColumns(t *extType, m *ast.InDecl, row string) {
	short := row
	if i := strings.LastIndex(row, "."); i >= 0 {
		short = row[i+1:]
	}
	rv, ok := mg.base(t.decl, short).(*ast.ValueDecl)
	if !ok {
		mg.bag.Add(diag.E1016, rangeOf(m.Name), t.name.Name, m.Name.Name, "its rows are not a value of its bounded context")
		return
	}
	key := mg.p.key(t.decl, short)
	cp, ok := mg.rows[key]
	if !ok {
		c := *rv
		c.Members = append([]ast.Member(nil), rv.Members...)
		cp = &c
		if mg.rows == nil {
			mg.rows = map[string]*ast.ValueDecl{}
		}
		mg.rows[key] = cp
		mg.p.Decls[mg.byName[key]] = cp
		mg.p.copied(rv, cp)
	}
	for _, id := range m.Select {
		var f *ast.FieldDecl
		for _, x := range *t.members {
			if fd, ok := x.(*ast.FieldDecl); ok && fd.Name.Name == id.Name {
				f = fd
			}
		}
		if f == nil {
			mg.bag.Add(diag.E1016, rangeOf(id), t.name.Name, m.Name.Name, ".select names fields of "+t.name.Name+": it has no field "+id.Name)
			continue
		}
		clash := false
		for _, x := range cp.Members {
			if fd, ok := x.(*ast.FieldDecl); ok && fd.Name.Name == id.Name {
				mg.bag.Add(diag.E1003, rangeOf(id), id.Name).Note(rangeOf(fd.Name), noteHere)
				clash = true
			}
		}
		if clash {
			continue
		}
		typ := f.Type
		if _, opt := typ.(*ast.OptionalType); !opt {
			typ = &ast.OptionalType{Elem: typ, Question: typ.End()}
		}
		col := &ast.FieldDecl{Name: &ast.Ident{NamePos: id.NamePos, Name: id.Name}, Type: typ}
		cp.Members = append(cp.Members, col)
		mg.p.origin[col] = true
	}
}

// orderIndex is the index the compiler builds for an added order (plan
// 0068, §4.1): the conditions the base's search always has (its
// equalities without ?), the addition's equalities without ?, then the
// order's keys. nil when the base's search is not known.
func (mg *merger) orderIndex(t *extType, b *ast.QueryDecl, m *ast.InDecl, o *ast.SortOption) *ast.IndexDecl {
	eqs, ok := QueryShape(b)
	if !ok {
		return nil
	}
	ix := &ast.IndexDecl{Index: o.Name.NamePos, Name: &ast.Ident{NamePos: o.Name.NamePos,
		Name: lowerFirst(mg.p.Extension) + m.Name.Name + upperFirst(o.Name.Name)}, Lparen: o.Lbrack, Rparen: o.Rbrack}
	seen := map[string]bool{}
	key := func(path []string, at source.Pos) {
		k := strings.Join(path, ".")
		if seen[k] {
			return
		}
		seen[k] = true
		var elems []*ast.Ident
		for _, n := range path {
			elems = append(elems, &ast.Ident{NamePos: at, Name: n})
		}
		ix.Keys = append(ix.Keys, &ast.SortKey{Path: &ast.Path{Elems: elems}})
	}
	for _, e := range eqs {
		key(e, o.Name.NamePos)
	}
	for _, e := range always(m.Where) {
		key(e, o.Name.NamePos)
	}
	for _, k := range o.Keys {
		if k.Path == nil {
			continue
		}
		var path []string
		for _, e := range k.Path.Elems {
			path = append(path, e.Name)
		}
		if seen[strings.Join(path, ".")] {
			continue
		}
		cp := *k
		ix.Keys = append(ix.Keys, &cp)
		seen[strings.Join(path, ".")] = true
	}
	return ix
}

// QueryShape is the equalities a list's search always has, by field path:
// .where(status == booked) gives status. false when the query is not one
// search of its own type's records (pageOf, another type's query).
func QueryShape(q *ast.QueryDecl) ([][]string, bool) {
	if q.Body == nil {
		return shapeMark(q)
	}
	var s *ast.SearchExpr
	for _, st := range q.Body.List {
		if r, ok := st.(*ast.ReturnStmt); ok {
			if x, ok := r.Result.(*ast.SearchExpr); ok && s == nil && !x.Agg {
				s = x
				continue
			}
			return nil, false
		}
	}
	if s == nil {
		return nil, false
	}
	return always(s.Where), true
}

// shapeMark reads a package's declaration of a list without its body: the
// shape its search had, @shape(status, …) (plan 0068).
func shapeMark(q *ast.QueryDecl) ([][]string, bool) {
	if q.Shape == nil {
		return nil, false
	}
	var out [][]string
	if q.Shape.Args != nil {
		for _, a := range q.Shape.Args.Args {
			out = append(out, strings.Split(exprPath(a.Value), "."))
		}
	}
	return out, true
}

// always are the equalities without ? of a condition joined with &&.
func always(x ast.Expr) [][]string {
	var out [][]string
	var walk func(ast.Expr)
	walk = func(x ast.Expr) {
		switch e := x.(type) {
		case *ast.ParenExpr:
			walk(e.X)
		case *ast.BinaryExpr:
			if e.Op.String() == "&&" {
				walk(e.X)
				walk(e.Y)
				return
			}
			if e.Op.String() != "==" {
				return
			}
			if _, opt := e.Y.(*ast.OptionalExpr); opt {
				return
			}
			if p := exprPath(e.X); p != "" {
				out = append(out, strings.Split(p, "."))
			}
		}
	}
	if x != nil {
		walk(x)
	}
	return out
}

// exprPath is a field path as written: a.b; "" for anything else.
func exprPath(x ast.Expr) string {
	switch e := x.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		if p := exprPath(e.X); p != "" {
			return p + "." + e.Sel.Name
		}
	}
	return ""
}

func isPublic(name string) bool {
	r := []rune(name)
	return len(r) > 0 && unicode.IsUpper(r[0])
}

func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}
