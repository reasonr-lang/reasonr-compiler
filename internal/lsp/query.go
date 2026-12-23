package lsp

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// Index answers an agent's and a person's questions about a module's names
// from the command line — where a name is used, its declaration's text, a
// rename — by the editor's name resolution (reasonr refs, show, rename).
type Index struct {
	dir  string
	snap *snapshot
}

// Symbol is a declared name: a type, a member, a field, a parameter, an
// enum value, an index, a role.
type Symbol struct {
	Name string `json:"name"` // full: Conversations.Share.Revoke, Conversations.Share.Revoke.by
	Kind string `json:"kind"` // aggregate, command, field, param…
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	def  *ast.Ident
}

// Ref is a use of a name.
type Ref struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	// In is the declaration the use stands in: a member (Conversations.Share.Revoke),
	// a screen, an app, a test ("test …"); Part is model, test, fake, demo or ui.
	In   string `json:"in"`
	Part string `json:"part"`
	Decl bool   `json:"decl,omitempty"` // the declaration itself
	Text string `json:"text"`           // the line, trimmed
	id   *ast.Ident
}

// Open loads the module in dir for questions.
func Open(dir string) (*Index, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	w := newWorkspace()
	m := w.module(filepath.Join(abs, "x.rr"))
	m.dir = abs
	snap, err := w.analyze(m, nil, "")
	if err != nil {
		return nil, err
	}
	return &Index{dir: abs, snap: snap}, nil
}

// Errors returns the module's errors: a name in a module that does not
// build may resolve only in part.
func (x *Index) Errors() []*diag.Diagnostic {
	var out []*diag.Diagnostic
	for _, ds := range x.snap.diagnostics() {
		for _, d := range ds {
			if d.Severity() == diag.Error {
				out = append(out, d)
			}
		}
	}
	return out
}

// Lookup finds the declarations a name means: a full name
// (Conversations.Share, Conversations.Share.Revoke, Conversations.Share.owner,
// Conversations.Share.Revoke.by), its end (Share.Revoke, Revoke) or a place
// in a file (contexts/x/model/a.rr:47:18, the column of the name).
func (x *Index) Lookup(name string) []Symbol {
	if file, line, col, ok := splitPlace(name); ok {
		if s, ok := x.at(file, line, col); ok {
			return []Symbol{s}
		}
		return nil
	}
	seen := map[*ast.Ident]bool{}
	var exact, suffix []Symbol
	x.eachName(func(f *module.File, r *resolver, path []ast.Node, id *ast.Ident) {
		t := r.resolve(path)
		if t == nil || t.key() == nil || seen[t.key()] {
			return
		}
		full := t.full()
		if full == "" {
			return
		}
		switch {
		case full == name:
			seen[t.key()] = true
			exact = append(exact, x.symbol(t, full))
		case strings.HasSuffix(full, "."+name):
			seen[t.key()] = true
			suffix = append(suffix, x.symbol(t, full))
		}
	})
	if len(exact) > 0 {
		return exact
	}
	sort.Slice(suffix, func(i, j int) bool { return suffix[i].Name < suffix[j].Name })
	return suffix
}

// at is the declaration of the name at a place in a file.
func (x *Index) at(file string, line, col int) (Symbol, bool) {
	// A path from the working directory, or from the module's.
	want := []string{file, filepath.Join(x.dir, file)}
	if a, err := filepath.Abs(file); err == nil {
		want = append(want, a)
	}
	for _, f := range x.files() {
		match := false
		for _, w := range want {
			match = match || samePath(f.Name, w) || samePath(filepath.Join(x.dir, f.Rel), w)
		}
		if !match {
			continue
		}
		sf := x.snap.mod.FileSet.File(f.AST.Pos())
		if sf == nil || line < 1 || line > sf.LineCount() {
			return Symbol{}, false
		}
		text := sf.LineText(line)
		off := byteOffset(text, col)
		_, t := newResolver(x.snap.model(f.Name)).at(f.AST, sf.LineStart(line)+source.Pos(off))
		if t == nil || t.key() == nil {
			return Symbol{}, false
		}
		full := t.full()
		if full == "" {
			full = t.name
		}
		return x.symbol(t, full), true
	}
	return Symbol{}, false
}

// Refs returns the uses of a declaration, the declaration first.
func (x *Index) Refs(s Symbol) []Ref {
	var out []Ref
	x.eachName(func(f *module.File, r *resolver, path []ast.Node, id *ast.Ident) {
		if id != s.def {
			if t := r.resolve(path); t == nil || t.key() != s.def {
				return
			}
		}
		ref := x.ref(f, path, id)
		ref.Decl = id == s.def
		out = append(out, ref)
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Decl != out[j].Decl {
			return out[i].Decl
		}
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}

// Source returns the text of a declaration with the comments and the
// annotations above it: its file, its first line and its lines.
func (x *Index) Source(s Symbol) (string, int, []string) {
	for _, f := range x.files() {
		var found []ast.Node
		walkIdents(f.AST, func(path []ast.Node) {
			if last(path) == ast.Node(s.def) {
				found = append([]ast.Node(nil), path...)
			}
		})
		if found == nil {
			continue
		}
		n := declaring(found)
		sf := x.snap.mod.FileSet.File(n.Pos())
		from, to := sf.Line(startOf(n)), sf.Line(n.End()-1)
		for to > from && strings.TrimSpace(sf.LineText(to)) == "" {
			to--
		}
		lines := make([]string, 0, to-from+1)
		for l := from; l <= to; l++ {
			lines = append(lines, strings.TrimRight(sf.LineText(l), "\r\n"))
		}
		return x.rel(f.Name), from, lines
	}
	return "", 0, nil
}

// Rename renames a declaration and its uses: the new texts of the files it
// changes, by path. It refuses a name the declaration's scope already has
// and a rename after which the module has more errors than before.
func (x *Index) Rename(s Symbol, to string) (map[string][]byte, int, error) {
	if !validName(to) {
		return nil, 0, fmt.Errorf("%q is not a name", to)
	}
	old := s.def.Name
	if old == to {
		return nil, 0, fmt.Errorf("the name is %s already", to)
	}
	if owner := strings.TrimSuffix(s.Name, "."+old); owner != s.Name {
		if len(x.Lookup(owner+"."+to)) > 0 {
			return nil, 0, fmt.Errorf("%s.%s is declared already", owner, to)
		}
	}
	refs := x.Refs(s)
	edits := map[string][]source.Range{}
	for _, r := range refs {
		f := x.snap.mod.FileSet.File(r.id.Pos())
		edits[f.Name()] = append(edits[f.Name()], source.Range{Start: r.id.Pos(), End: r.id.End()})
	}
	// The texts' keys name it: Agents.Agent.SetDelegates.externalIds "…"
	for _, f := range x.files() {
		textKeys(f, s.Name, old, x.snap.mod.FileSet, edits)
	}
	// A title names the parameters of its member: @title("Shared with {to}").
	if s.Kind == "param" {
		for _, f := range x.files() {
			x.placeholders(f, s, old, edits)
		}
	}
	out := map[string][]byte{}
	n := 0
	for name, rs := range edits {
		sf := x.fileByName(name)
		if sf == nil {
			continue
		}
		src := append([]byte(nil), sf.Src.Source()...)
		sort.Slice(rs, func(i, j int) bool { return rs[i].Start > rs[j].Start })
		base := x.snap.mod.FileSet.File(rs[0].Start)
		for k, r := range rs {
			if k > 0 && rs[k-1].Start == r.Start {
				continue // named twice (a key the references hold too)
			}
			a, b := base.Offset(r.Start), base.Offset(r.End)
			src = append(src[:a], append([]byte(to), src[b:]...)...)
			n++
		}
		out[name] = src
	}
	before := len(x.Errors())
	w := newWorkspace()
	m := w.module(filepath.Join(x.dir, "x.rr"))
	m.dir = x.dir
	snap, err := w.analyze(m, out, "")
	if err != nil {
		return nil, 0, err
	}
	after := (&Index{dir: x.dir, snap: snap}).Errors()
	if len(after) > before {
		var b strings.Builder
		_ = diag.WriteText(&b, snap.mod.FileSet, after)
		return nil, 0, fmt.Errorf("the rename leaves %d errors (%d before):\n%s", len(after), before, b.String())
	}
	// The texts' lock keeps the base text's hash by the same keys
	lock := filepath.Join(x.dir, "texts.lock")
	if lb, err := os.ReadFile(lock); err == nil {
		renamed := strings.TrimSuffix(s.Name, old) + to
		t := strings.ReplaceAll(string(lb), `"`+s.Name+`"`, `"`+renamed+`"`)
		t = strings.ReplaceAll(t, `"`+s.Name+`.`, `"`+renamed+`.`)
		if t != string(lb) {
			out[lock] = []byte(t)
		}
	}
	return out, n, nil
}

// textKeys adds the keys of the texts that name the declaration — by its
// full name, or without its context inside the context's texts — and the
// layout keys whose node names it (Screen:Agent.SetDelegates).
func textKeys(f *module.File, full, old string, fset *source.FileSet, edits map[string][]source.Range) {
	parts := strings.Split(full, ".")
	at := func(p *ast.Path) {
		if p == nil {
			return
		}
		for _, skip := range []int{0, 1} {
			want := parts[skip:]
			if len(want) == 0 || len(p.Elems) < len(want) {
				continue
			}
			same := true
			for i, w := range want {
				if p.Elems[i].Name != w {
					same = false
					break
				}
			}
			if same {
				id := p.Elems[len(want)-1]
				if id.Name == old {
					name := fset.File(id.Pos()).Name()
					edits[name] = append(edits[name], source.Range{Start: id.Pos(), End: id.End()})
				}
				return
			}
		}
	}
	ast.Inspect(f.AST, func(n ast.Node) bool {
		if e, ok := n.(*ast.TextEntry); ok && e.Key != nil {
			at(e.Key.Path)
			at(e.Key.Node)
		}
		return n != nil
	})
}

// placeholders adds the {name} of the parameter's or field's member titles.
func (x *Index) placeholders(f *module.File, s Symbol, old string, edits map[string][]source.Range) {
	owner := strings.TrimSuffix(s.Name, "."+old)
	ast.Inspect(f.AST, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		m, ok := n.(ast.Member)
		if !ok {
			return true
		}
		id := memberIdent(m)
		if id == nil {
			return true
		}
		r := newResolver(x.snap.model(f.Name))
		t := r.resolve([]ast.Node{f.AST, m, id})
		if t == nil || t.full() != owner {
			return true
		}
		// The title is not a child the walk visits: it is read from the member.
		v := reflect.ValueOf(m)
		if v.Kind() == reflect.Pointer {
			v = v.Elem()
		}
		tf := v.FieldByName("Title")
		if !tf.IsValid() {
			return false
		}
		is, ok := tf.Interface().(*ast.InterpString)
		if !ok || is == nil {
			return false
		}
		for _, part := range is.Parts {
			if id, ok := part.X.(*ast.Ident); ok && id.Name == old {
				name := x.snap.mod.FileSet.File(id.Pos()).Name()
				edits[name] = append(edits[name], source.Range{Start: id.Pos(), End: id.End()})
			}
		}
		return false
	})
}

func (x *Index) fileByName(name string) *module.File {
	for _, f := range x.files() {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func (x *Index) files() []*module.File {
	fs := append([]*module.File(nil), x.snap.mod.Base...)
	for _, t := range x.snap.mod.Extensions {
		fs = append(fs, t.Files...)
	}
	return fs
}

// eachName calls fn for every name of every file with its resolver.
func (x *Index) eachName(fn func(f *module.File, r *resolver, path []ast.Node, id *ast.Ident)) {
	x.snap.eachFile(func(f *module.File, r *resolver) {
		walkIdents(f.AST, func(path []ast.Node) {
			fn(f, r, path, last(path).(*ast.Ident))
		})
	})
}

func (x *Index) symbol(t *target, full string) Symbol {
	s := Symbol{Name: full, Kind: t.kindName(), def: t.key()}
	p := x.snap.mod.FileSet.Position(t.key().Pos())
	s.File, s.Line, s.Col = x.rel(p.Filename), p.Line, p.Column
	return s
}

func (x *Index) ref(f *module.File, path []ast.Node, id *ast.Ident) Ref {
	p := x.snap.mod.FileSet.Position(id.Pos())
	sf := x.snap.mod.FileSet.File(id.Pos())
	r := Ref{File: x.rel(p.Filename), Line: p.Line, Col: p.Column, id: id, Part: partOf(f)}
	if sf != nil {
		r.Text = strings.TrimSpace(sf.LineText(p.Line))
	}
	r.In = enclosing(path)
	return r
}

// rel is a path relative to the working directory when it is under it.
func (x *Index) rel(name string) string {
	if wd, err := os.Getwd(); err == nil {
		if r, err := filepath.Rel(wd, name); err == nil && !strings.HasPrefix(r, "..") {
			return r
		}
	}
	return name
}

// full is the name of a target as the model writes it in full.
func (t *target) full() string {
	switch t.kind {
	case tDecl:
		if t.decl != nil {
			return t.decl.Name
		}
	case tField, tEnumValue, tIndex:
		if t.decl != nil {
			return t.decl.Name + "." + t.name
		}
	case tMethod:
		if t.decl != nil && t.method != nil {
			return t.decl.Name + "." + t.method.Name
		}
	case tParam:
		if t.decl != nil && t.method != nil {
			return t.decl.Name + "." + t.method.Name + "." + t.name
		}
		if t.decl != nil {
			return t.decl.Name + "." + t.name
		}
	case tRole, tFeature, tTrait:
		return t.name
	}
	return ""
}

func (t *target) kindName() string {
	switch t.kind {
	case tLocal:
		return "local"
	case tParam:
		return "param"
	case tField:
		return "field"
	case tEnumValue:
		return "enum value"
	case tDecl:
		if t.decl != nil {
			return strings.TrimSpace(declKeyword(t.decl.Node))
		}
		return "type"
	case tMethod:
		if t.method != nil && t.method.Node != nil {
			return memberKeyword(t.method.Node)
		}
		return "method"
	case tIndex:
		return "index"
	case tRole:
		return "role"
	case tFeature:
		return "feature"
	case tTrait:
		return "trait"
	case tTraitMember:
		return "trait member"
	}
	return "name"
}

func declKeyword(d ast.Decl) string {
	switch d := d.(type) {
	case *ast.EntityDecl:
		switch {
		case d.IsActor:
			return "actor"
		case d.IsAggregate:
			return "aggregate"
		}
		return "entity"
	case *ast.ProjectionDecl:
		return "projection"
	case *ast.ValueDecl:
		return "value"
	case *ast.EnumDecl:
		return "enum"
	case *ast.ExternalDecl:
		return "external"
	case *ast.AppDecl:
		return "app"
	case *ast.ScreenDecl:
		return "screen"
	case *ast.SectionDecl:
		return "section"
	case *ast.PrimitiveDecl:
		return "primitive"
	case *ast.RoleDecl:
		return "role"
	case *ast.MigrationDecl:
		return "migration"
	}
	return "type"
}

func memberKeyword(m ast.Node) string {
	switch m.(type) {
	case *ast.CommandDecl:
		return "command"
	case *ast.EventDecl:
		return "event"
	case *ast.NotificationDecl:
		return "notification"
	case *ast.ErrorDecl:
		return "error"
	case *ast.QueryDecl:
		return "query"
	case *ast.RuleDecl:
		return "rule"
	case *ast.RequestDecl:
		return "request"
	case *ast.IndexDecl:
		return "index"
	case *ast.FieldDecl:
		return "field"
	}
	return "method"
}

// enclosing names the declaration a node path stands in.
func enclosing(path []ast.Node) string {
	var decl, member string
	for _, n := range path {
		switch n := n.(type) {
		case *ast.TestDecl:
			if n.Name != nil {
				if s, err := strconv.Unquote(n.Name.Value); err == nil {
					return "test " + strconv.Quote(s)
				}
				return "test " + n.Name.Value
			}
		case *ast.LetDecl:
			if n.Let != nil && n.Let.Name != nil {
				return "let " + n.Let.Name.Name
			}
		case ast.Decl:
			if id := declIdent(n); id != nil && decl == "" {
				decl = declKeyword(n) + " " + id.Name
			} else if decl == "" {
				decl = strings.TrimPrefix(fmt.Sprintf("%T", n), "*ast.")
			}
		case ast.Member:
			if id := memberIdent(n); id != nil && member == "" {
				member = memberKeyword(n) + " " + id.Name
			}
		}
	}
	switch {
	case decl != "" && member != "":
		return decl + " › " + member
	case decl != "":
		return decl
	}
	return member
}

func partOf(f *module.File) string {
	switch {
	case f.Fake:
		return "fake"
	case f.Demo:
		return "demo"
	case f.Test:
		return "test"
	case strings.Contains(filepath.ToSlash(f.Rel), "/screens/") || strings.HasPrefix(filepath.ToSlash(f.Rel), "apps/"):
		return "ui"
	}
	return "model"
}

// declaring is the innermost member or declaration of a path: what a
// declaration's name names.
func declaring(path []ast.Node) ast.Node {
	for i := len(path) - 1; i >= 0; i-- {
		n := path[i]
		switch n.(type) {
		case *ast.EnumValue, *ast.Param:
			return n
		}
		// A screen is both a declaration and a member: by its name.
		if m, ok := n.(ast.Member); ok && memberIdent(m) != nil {
			return n
		}
		if d, ok := n.(ast.Decl); ok && declIdent(d) != nil {
			return n
		}
	}
	return path[0]
}

// startOf is where a node's text starts: its comments and annotations above it.
func startOf(n ast.Node) source.Pos {
	start := n.Pos()
	v := reflect.ValueOf(n)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return start
	}
	if f := v.FieldByName("AnnPos"); f.IsValid() {
		if p, ok := f.Interface().(source.Pos); ok && p.IsValid() && p < start {
			start = p
		}
	}
	if f := v.FieldByName("Doc"); f.IsValid() {
		if d, ok := f.Interface().(*ast.CommentGroup); ok && d != nil && d.Pos().IsValid() && d.Pos() < start {
			start = d.Pos()
		}
	}
	return start
}

// splitPlace splits file.rr:line:col.
func splitPlace(s string) (string, int, int, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 || !strings.HasSuffix(parts[0], ".rr") {
		return "", 0, 0, false
	}
	line, err1 := strconv.Atoi(parts[1])
	col, err2 := strconv.Atoi(parts[2])
	return parts[0], line, col, err1 == nil && err2 == nil
}

// byteOffset is the byte offset of a column counted in runes from 1.
func byteOffset(line string, col int) int {
	i := 0
	for off := range line {
		if i == col-1 {
			return off
		}
		i++
	}
	return len(line)
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
