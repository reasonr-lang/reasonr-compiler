// Package std holds the standard catalog of UI primitives (RFC §22.8;
// RFC §22, decision 3): primitive declarations and default
// primitives for types. The catalog is included in every module
// implicitly, its names cannot be redeclared; platform runtimes implement it.
package std

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/parser"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// UIName is the catalog file name in diagnostics and the LSP.
const UIName = "std/ui.rr"

// UI is the source text of the catalog.
//
//go:embed ui.rr
var UI []byte

// RolesName is the file name of the standard role traits in diagnostics.
const RolesName = "std/roles.rr"

// Roles is the source text of the standard traits of configurable roles
// (plan 0029): std.Role and std.HasRoles, and the value RoleGrants. A
// module that includes one of them gets the value and the traits.
//
//go:embed roles.rr
var Roles []byte

// RuntimeName is the file name of the runtime's texts in diagnostics.
const RuntimeName = "std/runtime.rr"

// Runtime is the source text of the runtime's own texts (plan 0053, U1):
// texts blocks with keys ui.<name>, which a project's texts may give in
// another language or other words.
//
//go:embed runtime.rr
var Runtime []byte

var (
	runtimeOnce  sync.Once
	runtimeTexts map[string]map[string]string
)

// RuntimeTexts are the runtime's texts by language and key (ui.signIn),
// their placeholders as {name}.
func RuntimeTexts() map[string]map[string]string {
	runtimeOnce.Do(func() {
		runtimeTexts = map[string]map[string]string{}
		f, errs := parser.ParseFile(source.NewFileSet(), RuntimeName, Runtime)
		if len(errs) > 0 {
			panic(fmt.Sprintf("%s: %v", RuntimeName, errs[0]))
		}
		for _, d := range f.Decls {
			td, ok := d.(*ast.TextsDecl)
			if !ok {
				continue
			}
			m := runtimeTexts[td.Lang.Name]
			if m == nil {
				m = map[string]string{}
				runtimeTexts[td.Lang.Name] = m
			}
			for _, e := range td.Entries {
				m[e.Key.String()] = Template(e.Value)
			}
		}
	})
	return runtimeTexts
}

// Template is a text with its placeholders written as {name} and its ICU
// arguments as they are.
func Template(x ast.Expr) string {
	switch v := x.(type) {
	case *ast.BasicLit:
		return v.Value
	case *ast.InterpString:
		var b strings.Builder
		for _, part := range v.Parts {
			id, ok := part.X.(*ast.Ident)
			switch {
			case ok && part.Format != "":
				b.WriteString("{" + id.Name + ", " + part.Format + "}")
			case ok:
				b.WriteString("{" + id.Name + "}")
			default:
				b.WriteString(part.Text)
			}
		}
		return b.String()
	}
	return ""
}
