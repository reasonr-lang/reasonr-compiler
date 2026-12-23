// Package stats counts a model's sources as cloc does, and further: each
// line goes to the language's construct it belongs to (an aggregate, a
// command, a query, a value, a test…), to the part of the model it is in
// (model, acl, i18n, screens, tests…) and to its bounded context.
package stats

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/parser"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// Count is the size of a slice of sources.
type Count struct {
	Files    int `json:"files,omitempty"`
	Code     int `json:"code"`
	Comments int `json:"comments"`
	Blank    int `json:"blank"`
	Bytes    int `json:"bytes"`
	// Decls is how many constructs of a kind there are (in the kinds' table)
	Decls int `json:"decls,omitempty"`
}

func (c *Count) add(o Count) {
	c.Files += o.Files
	c.Code += o.Code
	c.Comments += o.Comments
	c.Blank += o.Blank
	c.Bytes += o.Bytes
	c.Decls += o.Decls
}

// Lines is every line, code or not.
func (c Count) Lines() int { return c.Code + c.Comments + c.Blank }

// Report is a model's statistics.
type Report struct {
	Root  string `json:"root"`
	Total Count  `json:"total"`
	// Groups are the parts gathered by what they are for: the program, its
	// tests, its localization, its interface
	Groups map[string]Count `json:"groups"`
	// Parts are the folders of a context (model, acl, i18n, screens,
	// tests, primitives…) and the model's own (apps, sections, primitives)
	Parts map[string]Count `json:"parts"`
	// Contexts holds each bounded context's parts; "-" is outside contexts
	Contexts map[string]map[string]Count `json:"contexts"`
	// Kinds are the language's constructs: code lines of the construct
	// itself (not of the constructs inside it), bytes and how many
	Kinds map[string]Count `json:"kinds"`
}

// Group names a part's purpose.
func Group(part string) string {
	switch part {
	case "tests", "demo", "perf":
		return "tests"
	case "i18n":
		return "localization"
	case "screens", "apps", "primitives", "sections", "ui":
		return "interface"
	}
	return "program"
}

// Of counts the .rr files under root.
func Of(root string) (*Report, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) && p != root {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".rr") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	r := &Report{Root: root, Groups: map[string]Count{}, Parts: map[string]Count{}, Contexts: map[string]map[string]Count{}, Kinds: map[string]Count{}}
	fset := source.NewFileSet()
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(root, f)
		ctx, part := Place(filepath.ToSlash(rel))
		c, kinds := File(fset, f, src)
		c.Files = 1
		r.Total.add(c)
		g := r.Groups[Group(part)]
		g.add(c)
		r.Groups[Group(part)] = g
		p := r.Parts[part]
		p.add(c)
		r.Parts[part] = p
		if r.Contexts[ctx] == nil {
			r.Contexts[ctx] = map[string]Count{}
		}
		cp := r.Contexts[ctx][part]
		cp.add(c)
		r.Contexts[ctx][part] = cp
		for k, v := range kinds {
			kc := r.Kinds[k]
			kc.add(v)
			r.Kinds[k] = kc
		}
	}
	return r, nil
}

// Place is a file's bounded context and part by its path: contexts/<C>/
// <part>/…; a file of the model's own folders (apps, sections,
// primitives, i18n) is outside contexts ("-").
func Place(rel string) (ctx, part string) {
	el := strings.Split(rel, "/")
	for i := 0; i+1 < len(el); i++ {
		if el[i] == "contexts" {
			ctx = el[i+1]
			if i+3 < len(el) {
				return ctx, partName(el[i+2])
			}
			return ctx, partOfFile(el[len(el)-1])
		}
	}
	if len(el) > 1 {
		return "-", partName(el[0])
	}
	return "-", partOfFile(el[0])
}

func partName(dir string) string {
	switch dir {
	case "test":
		return "tests"
	case "app":
		return "apps"
	}
	return dir
}

func partOfFile(name string) string {
	switch {
	case strings.HasSuffix(name, ".test.rr"):
		return "tests"
	case strings.HasSuffix(name, ".demo.rr"):
		return "demo"
	case strings.HasSuffix(name, ".perf.rr"):
		return "perf"
	case strings.HasSuffix(name, ".app.rr"):
		return "apps"
	case strings.HasSuffix(name, ".acl.rr") || strings.HasSuffix(name, ".fake.rr"):
		return "acl"
	case strings.HasPrefix(name, "texts."):
		return "i18n"
	}
	return "model"
}

// kindOf is the construct a node is, or "".
func kindOf(n ast.Node) string {
	switch x := n.(type) {
	case *ast.EntityDecl:
		switch {
		case x.IsActor:
			return "actor"
		case x.IsAggregate:
			return "aggregate"
		}
		return "entity"
	case *ast.ValueDecl:
		return "value"
	case *ast.EnumDecl:
		return "enum"
	case *ast.CommandDecl:
		return "command"
	case *ast.EventDecl:
		return "event"
	case *ast.QueryDecl:
		return "query"
	case *ast.ErrorDecl:
		return "error"
	case *ast.NotificationDecl:
		return "notification"
	case *ast.RuleDecl:
		return "rule"
	case *ast.MethodDecl:
		return "method"
	case *ast.CheckDecl:
		return "check"
	case *ast.RequestDecl:
		return "request"
	case *ast.ExternalDecl:
		return "external"
	case *ast.FakeDecl:
		return "fake"
	case *ast.ACLDecl:
		return "acl"
	case *ast.OnDecl:
		return "reaction"
	case *ast.FieldDecl, *ast.IDDecl:
		return "field"
	case *ast.IndexDecl:
		return "index"
	case *ast.MachineDecl:
		return "machine"
	case *ast.TimeoutDecl:
		return "timeout"
	case *ast.TestDecl:
		return "test"
	case *ast.TextsDecl:
		return "texts"
	case *ast.ScreenDecl:
		return "screen"
	case *ast.SectionDecl:
		return "section"
	case *ast.AppDecl:
		return "app"
	case *ast.PrimitiveDecl:
		return "primitive"
	case *ast.MigrationDecl:
		return "migration"
	case *ast.ScopeDecl:
		return "scope"
	case *ast.RoleDecl:
		return "role"
	case *ast.ProjectionDecl:
		return "projection"
	case *ast.TraitDecl:
		return "trait"
	case *ast.PermissionsDecl:
		return "permissions"
	case *ast.TourDecl:
		return "tour"
	case *ast.CourseDecl:
		return "course"
	case *ast.LetDecl:
		return "let"
	case *ast.NativeDecl:
		return "native"
	case *ast.RollupDecl:
		return "rollup"
	}
	return ""
}

// File counts one file: its lines, and each code line's construct (the
// innermost one around it; "other" outside any).
func File(fset *source.FileSet, name string, src []byte) (Count, map[string]Count) {
	sf := fset.AddFile(name, src)
	tree, _ := parser.Parse(sf)
	lines := strings.Split(string(src), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	owner := make([]string, len(lines)+2)
	span := make([]int, len(lines)+2)
	decls := map[string]int{}
	ast.Inspect(tree, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		k := kindOf(n)
		if k == "" {
			return true
		}
		decls[k]++
		// A field and an index are their type's lines
		if k == "field" || k == "index" {
			return true
		}
		a, b := sf.Line(n.Pos()), sf.Line(n.End()-1)
		if b < a {
			b = a
		}
		for l := a; l <= b && l < len(owner); l++ {
			if owner[l] == "" || span[l] >= b-a {
				owner[l], span[l] = k, b-a
			}
		}
		return true
	})
	var c Count
	kinds := map[string]Count{}
	for i, text := range lines {
		t := strings.TrimSpace(text)
		size := len(text) + 1
		c.Bytes += size
		switch {
		case t == "":
			c.Blank++
		case strings.HasPrefix(t, "#"):
			c.Comments++
		default:
			c.Code++
			k := owner[i+1]
			if k == "" {
				k = "other"
			}
			kc := kinds[k]
			kc.Code++
			kc.Bytes += size
			kinds[k] = kc
		}
	}
	for k, n := range decls {
		kc := kinds[k]
		kc.Decls += n
		kinds[k] = kc
	}
	return c, kinds
}
