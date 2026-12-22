package sema

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Streams of external systems (plan 0065): stream name(key T.Id) reads
// T.Query. The system sends text to the subscribers of a record through
// the engine; nothing is stored, and a command never sends it.

// isStream reports whether a request method is a stream.
func isStream(m *types.Method) bool {
	r, ok := m.Node.(*ast.RequestDecl)
	return ok && r.Stream
}

// checkStream checks a stream's key and the query that admits its
// subscribers: one parameter, an entity's id; reads names a public query of
// that entity whose only parameter is of the key's type.
func (c *checker) checkStream(td *types.Decl, m *ast.RequestDecl) {
	header := rangeOf(m.Name)
	if m.Params == nil || len(m.Params.List) != 1 {
		c.bag.Add(diag.E1292, header, m.Name.Name, "a stream has one parameter, the id of the record it streams for: stream output(run Run.Id) reads Run.Card")
		return
	}
	p := m.Params.List[0]
	md := td.Method(m.Name.Name)
	if md == nil || len(md.Params) != 1 {
		return // a repeated name: E0102
	}
	id, ok := types.Unwrap(md.Params[0].Type).(*types.ID)
	if !ok || id.Owner == nil {
		c.bag.Add(diag.E1292, rangeOf(p.Type), m.Name.Name, "its parameter is the id of a record (Run.Id): its subscribers are those who may read that record")
		return
	}
	if m.Reads == nil {
		c.bag.Add(diag.E1292, header, m.Name.Name, "reads names the query whose access admits a subscriber: stream "+m.Name.Name+"("+p.Name.Name+" "+id.Owner.Name+".Id) reads "+id.Owner.Name+".Card")
		return
	}
	pp := path(m.Reads)
	if len(pp) < 2 {
		c.bag.Add(diag.E1292, rangeOf(m.Reads), m.Name.Name, "reads names a query: Type.Query")
		return
	}
	d, n := c.lookupPrefix(m.Reads, names(pp[:len(pp)-1]))
	var q *types.Method
	if d != nil && n == len(pp)-1 {
		q = d.Method(pp[len(pp)-1].Name)
	}
	switch {
	case q == nil || q.Kind != types.Query || !q.Public():
		c.bag.Add(diag.E1292, rangeOf(m.Reads), m.Name.Name, "reads names a public query: "+c.sourceText(m.Reads)+" is not one")
	case d != id.Owner:
		c.bag.Add(diag.E1292, rangeOf(m.Reads), m.Name.Name, "reads names a query of "+id.Owner.Name+", the type of its key")
	case len(q.Params) != 1 || !identical(types.Unwrap(q.Params[0].Type), id):
		c.bag.Add(diag.E1292, rangeOf(m.Reads), m.Name.Name, "the query takes the key alone: "+d.Name+"."+q.Name+"("+p.Name.Name+" "+id.Owner.Name+".Id)")
	default:
		c.info.Streams[m] = &Stream{Key: id.Owner, Reads: d, Query: q}
	}
}
