package bytecode

import (
	_ "embed"
	"go/ast"
	"go/parser"
	"go/token"
	"sync"
)

// The operations' source: their Go identifiers are read from it, so a
// generator of Go code naming an operation (compiler plan 0055) follows
// op.go by construction.
//
//go:embed op.go
var opSource []byte

var (
	identsOnce sync.Once
	idents     map[string]Op
)

// Ident returns the operation a Go identifier of this package names
// ("OpMove", "OpBrNone").
func Ident(name string) (Op, bool) {
	identsOnce.Do(func() {
		idents = map[string]Op{"OpBrNone": OpBrNone, "OpBrSome": OpBrSome, "OpExpectEvent": OpExpectEvent}
		f, err := parser.ParseFile(token.NewFileSet(), "op.go", opSource, parser.SkipObjectResolution)
		if err != nil {
			panic("bytecode: op.go: " + err.Error())
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST || len(g.Specs) == 0 {
				continue
			}
			if first := g.Specs[0].(*ast.ValueSpec); first.Names[0].Name != "OpWide" {
				continue
			}
			for i, s := range g.Specs { // the operations by iota, in order
				if name := s.(*ast.ValueSpec).Names[0].Name; Op(i) < numFixedOps {
					idents[name] = Op(i)
				}
			}
		}
	})
	op, ok := idents[name]
	return op, ok
}
