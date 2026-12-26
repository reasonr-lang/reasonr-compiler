package module

import (
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// DeclFile is a base file without its bodies, as a package holds it (plan
// 0068): the declarations an extension is checked and lowered against —
// types, fields, signatures, screens —, never a command's, a query's, a
// rule's, a reaction's or a test's code. Its flags are the file's in the
// base's module.
type DeclFile struct {
	Rel        string
	Text       string
	Context    string
	App        string
	Dep        string
	Primitives bool
	Traits     bool
	Texts      bool
	Sections   bool
	Fake       bool
}

// Declarations are the base's files without their bodies: a production
// package leaves out the fakes, a test package keeps them; neither holds a
// test. A list's search shape goes into @shape (QueryShape).
func (m *Module) Declarations(test bool) []DeclFile {
	var out []DeclFile
	for _, f := range m.Base {
		if f.Test || f.Outside || f.Fake && !test {
			continue
		}
		text := stubText(f)
		if strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, DeclFile{Rel: f.Rel, Text: text, Context: f.Context, App: f.App, Dep: f.Dep,
			Primitives: f.Primitives, Traits: f.Traits, Texts: f.Texts, Sections: f.Sections, Fake: f.Fake})
	}
	return out
}

// stubText is a file's declarations without bodies, line for line as
// written: the lines of each declaration and member up to its body, its
// ## lines above it.
func stubText(f *File) string {
	src := f.Src.Source()
	lines := strings.SplitAfter(string(src), "\n")
	line := func(p source.Pos) int { return f.Src.Line(p) } // from 1
	var b strings.Builder
	emit := func(from, to int, before string) {
		doc := from
		for doc > 1 && strings.HasPrefix(strings.TrimSpace(lines[doc-2]), "##") {
			doc-- // the ## lines above belong to it
		}
		for i := doc; i < from; i++ {
			b.WriteString(lines[i-1])
		}
		if before != "" {
			l := lines[from-1]
			b.WriteString(l[:len(l)-len(strings.TrimLeft(l, " "))] + before + "\n")
		}
		for i := from; i <= to && i <= len(lines); i++ {
			b.WriteString(lines[i-1])
			if !strings.HasSuffix(lines[i-1], "\n") {
				b.WriteString("\n")
			}
		}
	}
	for _, d := range f.AST.Decls {
		switch d := d.(type) {
		case *ast.TestDecl, *ast.LetDecl, *ast.CourseDecl, *ast.BadDecl:
			continue
		case *ast.MigrationDecl:
			emit(line(d.Pos()), line(d.Name.End()), "")
		case *ast.ScopeDecl:
			emit(line(d.Pos()), line(d.Target.End()), "")
		case *ast.EntityDecl:
			stubMembers(d.Pos(), d.Members, line, emit)
		case *ast.ValueDecl:
			stubMembers(d.Pos(), d.Members, line, emit)
		case *ast.TraitDecl:
			stubMembers(d.Pos(), d.Members, line, emit)
		case *ast.ExternalDecl:
			stubMembers(d.Pos(), d.Members, line, emit)
		case *ast.FakeDecl:
			stubMembers(d.Pos(), d.Members, line, emit)
		case *ast.ACLDecl:
			stubMembers(d.Pos(), d.Members, line, emit)
		default:
			emit(line(d.Pos()), line(d.End()-1), "")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// stubMembers emits a declaration's header and its members without their
// bodies; a reaction and a check are code, and go.
func stubMembers(start source.Pos, members []ast.Member, line func(source.Pos) int, emit func(from, to int, before string)) {
	first := 0
	for _, m := range members {
		if _, bad := m.(*ast.BadMember); !bad {
			first = line(m.Pos())
			break
		}
	}
	if first == 0 {
		emit(line(start), line(start), "")
		return
	}
	emit(line(start), first-1, "")
	for _, m := range members {
		switch m := m.(type) {
		case *ast.OnDecl, *ast.CheckDecl, *ast.BadMember:
		case *ast.CommandDecl:
			emit(line(m.Pos()), line(m.Params.End()-1), "")
		case *ast.QueryDecl:
			shape := ""
			if eqs, ok := QueryShape(m); ok && m.Body != nil && m.Shape == nil {
				var parts []string
				for _, e := range eqs {
					parts = append(parts, strings.Join(e, "."))
				}
				shape = "@shape(" + strings.Join(parts, ", ") + ")"
			}
			emit(line(m.Pos()), line(m.Result.End()-1), shape)
		case *ast.RuleDecl:
			emit(line(m.Pos()), line(m.Result.End()-1), "")
		case *ast.EventDecl:
			end := m.Name.End()
			if m.Params != nil {
				end = m.Params.End()
			}
			emit(line(m.Pos()), line(end-1), "")
		case *ast.MethodDecl:
			end := m.Params.End()
			if m.Result != nil {
				end = m.Result.End()
			}
			emit(line(m.Pos()), line(end-1), "")
		case *ast.RequestDecl:
			end := m.Params.End()
			emit(line(m.Pos()), line(end-1), "")
		default:
			emit(line(m.Pos()), line(m.End()-1), "")
		}
	}
}
