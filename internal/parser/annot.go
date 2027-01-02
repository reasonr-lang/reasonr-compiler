package parser

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
)

// parseAnnotations reads the annotations in front of a declaration, a member
// or a parameter (plan 0025). A line of annotations of its own annotates the
// declaration on the next line.
func (p *parser) parseAnnotations() *annotations {
	a := &annotations{p: p}
	for p.at(token.AT) {
		ann := &ast.Annotation{At: p.tok.Pos}
		p.next()
		ann.Name = p.parseDottedName()
		switch {
		case p.at(token.LPAREN) && p.tok.Pos == ann.Name.End() && ann.Name.Name == "sorts":
			ann.Args = p.parseSortOptions(ann)
		case p.at(token.LPAREN) && p.tok.Pos == ann.Name.End():
			ann.Args = p.parseArgs()
		}
		a.list = append(a.list, ann)
		if !a.start.IsValid() {
			a.start = ann.At
		}
		if p.at(token.NEWLINE) {
			switch p.peek(1).Kind {
			case token.INDENT, token.DEDENT, token.EOF:
			default:
				p.next() // the annotated declaration is on the next line
			}
		}
	}
	return a
}

// parseSortOptions parses the parentheses of @sorts: name: [keys], … (plan 0026).
func (p *parser) parseSortOptions(ann *ast.Annotation) *ast.ArgList {
	l := &ast.ArgList{Lparen: p.tok.Pos}
	p.next()
	for p.at(token.IDENT) {
		o := &ast.SortOption{Name: p.parseIdent()}
		p.expect(token.COLON)
		o.Lbrack = p.expect(token.LBRACK)
		o.Keys = p.parseSortKeys(false)
		o.Rbrack = p.expectClose(token.RBRACK)
		ann.Sorts = append(ann.Sorts, o)
		if !p.at(token.COMMA) {
			break
		}
		p.next()
	}
	l.Rparen = p.expectClose(token.RPAREN)
	return l
}

// annotations are the annotations read and not yet applied to a node.
type annotations struct {
	p     *parser
	list  []*ast.Annotation
	start source.Pos // the first annotation read, or NoPos
}

// doc is the documentation of the annotated declaration: doc, read at
// the first annotation, or "##" at the end of the line where the
// declaration itself starts — the formatter puts the annotations on lines
// of their own — or at the end of the annotations' last line, which an
// annotation written on several lines ends: `@title(\n  "…",\n)  ## …`
// (the formatter joins it onto one); with both, the annotations' line.
func (a *annotations) doc(doc *ast.CommentGroup) *ast.CommentGroup {
	if doc != nil || !a.start.IsValid() {
		return doc
	}
	// The annotations' last line first, as when they are on one line: the
	// formatter joins them onto one, and the documentation stays.
	if d := a.p.lineDocs[a.p.file.Line(a.p.prevEnd)]; d != nil {
		return d
	}
	return a.p.lineDocs[a.p.file.Line(a.p.tok.Pos)]
}

// pos is the start of the annotations, or NoPos.
func (a *annotations) pos() source.Pos {
	if a == nil {
		return source.NoPos
	}
	return a.start
}

// has reports whether an annotation with the name is there.
func (a *annotations) has(name string) bool {
	if a == nil {
		return false
	}
	for _, ann := range a.list {
		if ann.Name.Name == name {
			return true
		}
	}
	return false
}

// take removes and returns the first annotation with the name, or nil.
func (a *annotations) take(name string) *ast.Annotation {
	if a == nil {
		return nil
	}
	for i, ann := range a.list {
		if ann.Name.Name == name {
			a.list = append(a.list[:i], a.list[i+1:]...)
			return ann
		}
	}
	return nil
}

// language are the annotations of the language: misplaced, they are
// E0023, never the semantic marks of a type or an index.
var language = map[string]bool{
	"auto": true, "background": true, "cache": true, "exported": true, "icon": true, "file": true, "freetext": true, "sharded": true, "configurable": true, "slo": true, "create": true, "default": true, "feature": true, "invariant": true, "language": true, "lesson": true,
	"mcp": true, "pending": true, "personal": true, "platforms": true, "prepares": true, "rarely": true, "required": true, "sensitive": true, "shape": true, "sorts": true, "text": true, "title": true, "unique": true, "was": true, "when": true,
}

// rest removes and returns the annotations no rule took that are not the
// language's: the marks of a type or an index (plan 0026), which the
// checker reviews. A misplaced language annotation stays for done.
func (a *annotations) rest() []*ast.Annotation {
	if a == nil {
		return nil
	}
	var out, keep []*ast.Annotation
	for _, ann := range a.list {
		if language[ann.Name.Name] {
			keep = append(keep, ann)
		} else {
			out = append(out, ann)
		}
	}
	a.list = keep
	return out
}

// done reports every annotation that no rule took: it is not allowed where it stands.
func (a *annotations) done() {
	if a == nil {
		return
	}
	for _, ann := range a.list {
		a.p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0023, ann.Name.Name)
	}
	a.list = nil
}

// annArgs is the number of arguments of an annotation; @name without
// parentheses has none.
func annArgs(ann *ast.Annotation) int {
	if ann == nil || ann.Args == nil {
		return 0
	}
	return len(ann.Args.Args)
}

// arg returns the i-th argument of an annotation, or nil.
func annArg(ann *ast.Annotation, i int) ast.Expr {
	if ann == nil || ann.Args == nil || i >= len(ann.Args.Args) {
		return nil
	}
	return ann.Args.Args[i].Value
}

// annIdent returns the i-th argument of an annotation as a name; a missing or
// non-name argument is an error.
func (p *parser) annIdent(ann *ast.Annotation, i int) *ast.Ident {
	x := annArg(ann, i)
	if id, ok := x.(*ast.Ident); ok {
		return id
	}
	end := ann.End()
	p.error(source.Range{Start: ann.Pos(), End: end}, diag.E0012, wantName, "@"+ann.Name.Name)
	if x != nil {
		end = x.Pos() // in its place, before the next arguments
	}
	return &ast.Ident{NamePos: end}
}

// annMethod returns a method's old name: Close, or Desk.Close for a method
// that moved from another type of its context (plan 0047: a report that
// moved from its counters to the events), as one name with a dot.
func (p *parser) annMethod(ann *ast.Annotation) *ast.Ident {
	if sel, ok := annArg(ann, 0).(*ast.SelectorExpr); ok {
		if t, ok := sel.X.(*ast.Ident); ok {
			return &ast.Ident{NamePos: t.NamePos, Name: t.Name + "." + sel.Sel.Name}
		}
	}
	return p.annIdent(ann, 0)
}

// annString returns the only argument of an annotation as a string
// literal; anything else is an error.
func (p *parser) annString(ann *ast.Annotation) *ast.BasicLit {
	if annArgs(ann) == 1 {
		if x, ok := annArg(ann, 0).(*ast.BasicLit); ok && x.Kind == token.STRING {
			return x
		}
	}
	p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0012, wantString, "@"+ann.Name.Name)
	return &ast.BasicLit{ValuePos: ann.End(), Kind: token.STRING}
}

// sensitiveOf takes @sensitive or @sensitive(subject) and turns it into the
// node; @personal, its name of v0.7, is taken too and marked Old (E0907).
func (p *parser) sensitiveOf(anns *annotations) *ast.Personal {
	ann, old := anns.take("sensitive"), false
	if ann == nil {
		ann, old = anns.take("personal"), true
	}
	if ann == nil {
		return nil
	}
	pers := &ast.Personal{PersonalPos: ann.Name.Pos(), Old: old}
	if x := annArg(ann, 0); x != nil {
		pers.Subject = exprPath(x)
		if pers.Subject == nil {
			p.error(source.Range{Start: x.Pos(), End: x.End()}, diag.E0012, wantName, describeExpr(x))
		}
		pers.Rparen = ann.Args.Rparen
	}
	return pers
}

// mcpOf takes @mcp("…") or @mcp(hidden); any other argument is E0012.
func (p *parser) mcpOf(anns *annotations) *ast.MCP {
	ann := anns.take("mcp")
	if ann == nil {
		return nil
	}
	m := &ast.MCP{At: ann.Pos(), Rparen: ann.End() - 1}
	if annArgs(ann) == 1 {
		switch x := annArg(ann, 0).(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				m.Text = x
				return m
			}
		case *ast.Ident:
			if x.Name == "hidden" {
				m.Hidden = x
				return m
			}
		}
	}
	p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0012, wantMCP, "@mcp")
	return nil
}

// sloOf takes @slo(p99: 10ms): percentiles p50, p80, p95 and p99, each
// at most once, by duration literals; anything else is E0012.
func (p *parser) sloOf(anns *annotations) *ast.Annotation {
	ann := anns.take("slo")
	if ann == nil {
		return nil
	}
	seen := map[string]bool{}
	ok := ann.Args != nil && len(ann.Args.Args) > 0
	for _, a := range argsOf(ann) {
		lit, isLit := a.Value.(*ast.BasicLit)
		if a.Name == nil || seen[a.Name.Name] || !isLit || lit.Kind != token.DURATION {
			ok = false
			break
		}
		switch a.Name.Name {
		case "p50", "p80", "p95", "p99":
			seen[a.Name.Name] = true
		default:
			ok = false
		}
	}
	if !ok {
		p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0012, wantSLO, "@slo")
		return nil
	}
	return ann
}

// fileOf takes @file(kind: image|pdf|any, max: 10MB) (plan 0049): the kind
// of a file, its largest size, or both, each at most once; anything else is
// E0012. The checker sees that it stands on a file.
func (p *parser) fileOf(anns *annotations) *ast.Annotation {
	ann := anns.take("file")
	if ann == nil {
		return nil
	}
	seen := map[string]bool{}
	ok := ann.Args != nil && len(ann.Args.Args) > 0
	for _, a := range argsOf(ann) {
		if a.Name == nil || seen[a.Name.Name] {
			ok = false
			break
		}
		seen[a.Name.Name] = true
		switch x := a.Value.(type) {
		case *ast.Ident:
			ok = ok && a.Name.Name == "kind" && FileKinds[x.Name]
		case *ast.BasicLit:
			ok = ok && a.Name.Name == "max" && x.Kind == token.SIZE
		default:
			ok = false
		}
	}
	if !ok {
		p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0012, wantFile, "@file")
		return nil
	}
	return ann
}

// freeTextOf takes @freetext, @freetext(sensitive) and @freetext(patterns:
// ["BK-[0-9]{{6}}"]) (plan 0054): text a person types, scanned for personal
// data on its way out, sensitive too, with the model's own formats;
// anything else is E0012.
func (p *parser) freeTextOf(anns *annotations) *ast.Annotation {
	ann := anns.take("freetext")
	if ann == nil {
		return nil
	}
	ok := true
	seen := map[string]bool{}
	for _, a := range argsOf(ann) {
		switch {
		case a.Name == nil:
			id, isID := a.Value.(*ast.Ident)
			ok = ok && isID && id.Name == "sensitive" && !seen["sensitive"]
			seen["sensitive"] = true
		case a.Name.Name == "patterns" && !seen["patterns"]:
			seen["patterns"] = true
			list, isList := a.Value.(*ast.BracketExpr)
			ok = ok && isList && len(list.Elems) > 0
			if isList {
				for _, e := range list.Elems {
					lit, isLit := e.(*ast.BasicLit)
					ok = ok && isLit && lit.Kind == token.STRING
				}
			}
		default:
			ok = false
		}
	}
	if !ok {
		p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0012, wantFreeText, "@freetext")
		return nil
	}
	// @freetext(sensitive) is sensitive as @sensitive is: the parser gives
	// the node, the checker and the schema the rest.
	if seen["sensitive"] && !anns.has("sensitive") {
		anns.list = append(anns.list, &ast.Annotation{At: ann.At, Name: &ast.Ident{NamePos: ann.Name.Pos(), Name: "sensitive"}})
	}
	return ann
}

// shardedOf takes @sharded(n) (plan 0049): a counter spread over n rows,
// n an integer literal; anything else is E0012. The checker sees the range
// and that the field is a counter only blind writes add to.
func (p *parser) shardedOf(anns *annotations) *ast.Annotation {
	ann := anns.take("sharded")
	if ann == nil {
		return nil
	}
	if annArgs(ann) == 1 && argsOf(ann)[0].Name == nil {
		if lit, ok := annArg(ann, 0).(*ast.BasicLit); ok && lit.Kind == token.INT {
			return ann
		}
	}
	p.error(source.Range{Start: ann.Pos(), End: ann.End()}, diag.E0012, wantSharded, "@sharded")
	return nil
}

// FileKinds are the kinds of @file: what a file's media type is.
var FileKinds = map[string]bool{"image": true, "pdf": true, "any": true}

func argsOf(ann *ast.Annotation) []*ast.Arg {
	if ann.Args == nil {
		return nil
	}
	return ann.Args.Args
}

// exprPath turns a name or a chain of selectors into a path, or nil.
func exprPath(x ast.Expr) *ast.Path {
	switch x := x.(type) {
	case *ast.Ident:
		return &ast.Path{Elems: []*ast.Ident{x}}
	case *ast.SelectorExpr:
		if x.Safe {
			return nil
		}
		if base := exprPath(x.X); base != nil {
			base.Elems = append(base.Elems, x.Sel)
			return base
		}
	}
	return nil
}

func describeExpr(x ast.Expr) string { return "an expression" }

// oldSyntax reports a construct of v0.2 and skips the rest of the line.
func (p *parser) oldSyntax(what, instead string) {
	p.error(p.tokRange(), diag.E0022, what, instead)
	for !p.atLineEnd() {
		p.next()
	}
}
