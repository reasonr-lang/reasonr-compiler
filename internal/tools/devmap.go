package tools

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// The model's map for agents (plan 0051, G4): a large model given in three
// levels, built from the sources on demand — the map of the bounded
// contexts, their ACL edges, aggregates and apps (ModelMap); the public
// surface of the contexts a feature touches (Surface); and the files of
// the ones it changes (ContextFiles). Find searches by name and by the
// model's own texts. The language makes the surface enough: a command
// reaches another context only through its ACL and its public commands
// and queries.

// MapContext is a bounded context on the map.
type MapContext struct {
	Name       string    `json:"name"`
	Doc        string    `json:"doc,omitempty"`
	Aggregates []MapType `json:"aggregates"`
	Files      int       `json:"files"`
}

// MapType is an aggregate, an actor or a projection by its counts.
type MapType struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Doc      string `json:"doc,omitempty"`
	Commands int    `json:"commands"`
	Queries  int    `json:"queries"`
	Events   int    `json:"events"`
}

// MapEdge is an ACL: From's events and actors as To sees them.
type MapEdge struct {
	From   string   `json:"from"`
	To     string   `json:"to"`
	Events []string `json:"events,omitempty"`
	Actors []string `json:"actors,omitempty"`
}

// MapApp is an app with the actors that enter it and the contexts it acts in.
type MapApp struct {
	Name     string   `json:"name"`
	Title    string   `json:"title,omitempty"`
	Actors   []string `json:"actors,omitempty"`
	Contexts []string `json:"contexts"`
}

// ModelMap is the first level: loaded first, always.
type ModelMap struct {
	Contexts []MapContext `json:"contexts"`
	ACLs     []MapEdge    `json:"acls"`
	Apps     []MapApp     `json:"apps"`
}

// BuildMap builds the model's map.
func BuildMap(p *module.Program, info *sema.Info) *ModelMap {
	byCtx := map[string]*MapContext{}
	ctx := func(name string) *MapContext {
		c := byCtx[name]
		if c == nil {
			c = &MapContext{Name: name}
			byCtx[name] = c
		}
		return c
	}
	for _, f := range p.Files {
		if f.Context != "" && f.Dep == "" {
			ctx(f.Context).Files++
		}
	}
	for _, d := range info.DeclList {
		if d.Context == "" || d.Owner != nil || d.Kind != types.EntityDecl && d.Kind != types.ActorDecl && d.Kind != types.ProjectionDecl {
			continue
		}
		if p.Virtual[d.Node] {
			continue // an ACL's queries: the ACL edges show them
		}
		t := MapType{Name: d.Short, Kind: d.Kind.String(), Doc: firstLine(docText(d.Node))}
		if e, ok := d.Node.(*ast.EntityDecl); ok && e.IsAggregate {
			t.Kind = "aggregate"
		}
		for _, m := range d.Methods {
			switch {
			case m.Kind == types.Command && m.Public():
				t.Commands++
			case m.Kind == types.Query && m.Public():
				t.Queries++
			case m.Kind == types.Event:
				t.Events++
			}
		}
		c := ctx(d.Context)
		c.Aggregates = append(c.Aggregates, t)
	}
	out := &ModelMap{}
	for _, c := range byCtx {
		sort.Slice(c.Aggregates, func(i, j int) bool { return c.Aggregates[i].Name < c.Aggregates[j].Name })
		c.Doc = contextDoc(c)
		out.Contexts = append(out.Contexts, *c)
	}
	sort.Slice(out.Contexts, func(i, j int) bool { return out.Contexts[i].Name < out.Contexts[j].Name })
	for _, a := range info.ACLs {
		e := MapEdge{From: a.Source, To: a.Context}
		for _, m := range a.Node.Members {
			switch m := m.(type) {
			case *ast.OnDecl:
				e.Events = append(e.Events, strings.Join(append(names(m.Path), m.Event.Name), "."))
			case *ast.ActorAsDecl:
				if m.To != nil {
					e.Actors = append(e.Actors, m.To.Name)
				}
			}
		}
		out.ACLs = append(out.ACLs, e)
	}
	sort.Slice(out.ACLs, func(i, j int) bool {
		return out.ACLs[i].From+out.ACLs[i].To < out.ACLs[j].From+out.ACLs[j].To
	})
	if info.UI != nil {
		for _, a := range info.UI.Apps {
			if a.Module != "" {
				continue
			}
			ma := MapApp{Name: a.Name, Title: a.Title}
			for _, x := range a.Actors {
				ma.Actors = append(ma.Actors, x.Name)
			}
			seen := map[string]bool{}
			for _, s := range info.UI.Screens {
				if s.Decl == nil || s.Decl.Context == "" || seen[s.Decl.Context] || !slices.Contains(s.Apps, a) {
					continue
				}
				seen[s.Decl.Context] = true
				ma.Contexts = append(ma.Contexts, s.Decl.Context)
			}
			sort.Strings(ma.Contexts)
			out.Apps = append(out.Apps, ma)
		}
	}
	return out
}

// contextDoc describes a context by its aggregates' lines.
func contextDoc(c *MapContext) string {
	var docs []string
	for _, t := range c.Aggregates {
		if t.Kind == "aggregate" && t.Doc != "" && len(docs) < 2 {
			docs = append(docs, t.Name+": "+t.Doc)
		}
	}
	return strings.Join(docs, "; ")
}

// WriteMap prints the map as text.
func WriteMap(w io.Writer, m *ModelMap) error {
	var b strings.Builder
	b.WriteString("# The model's map: its bounded contexts, ACLs and apps\n")
	for _, c := range m.Contexts {
		fmt.Fprintf(&b, "\n## %s (%d files)\n", c.Name, c.Files)
		for _, t := range c.Aggregates {
			fmt.Fprintf(&b, "- %s %s: %d commands, %d queries, %d events", t.Kind, t.Name, t.Commands, t.Queries, t.Events)
			if t.Doc != "" {
				fmt.Fprintf(&b, " — %s", t.Doc)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n## ACLs (source → receiver)\n")
	for _, e := range m.ACLs {
		fmt.Fprintf(&b, "- %s → %s", e.From, e.To)
		if len(e.Events) > 0 {
			fmt.Fprintf(&b, ": on %s", strings.Join(e.Events, ", "))
		}
		if len(e.Actors) > 0 {
			fmt.Fprintf(&b, "; actors %s", strings.Join(e.Actors, ", "))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Apps\n")
	for _, a := range m.Apps {
		fmt.Fprintf(&b, "- %s (%s): in %s\n", a.Name, strings.Join(a.Actors, ", "), strings.Join(a.Contexts, ", "))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// SurfaceMethod is a public command or query, an event or an error.
type SurfaceMethod struct {
	Type      string `json:"type"`
	Signature string `json:"signature"`
	Doc       string `json:"doc,omitempty"`
}

// SurfaceContext is the second level: a context's public surface.
type SurfaceContext struct {
	Name     string          `json:"name"`
	Commands []SurfaceMethod `json:"commands"`
	Queries  []SurfaceMethod `json:"queries"`
	Events   []SurfaceMethod `json:"events"`
	Errors   []SurfaceMethod `json:"errors"`
	// ACLs are the ACLs the context holds (its sources); Reactors the
	// contexts that react to its events, with the events.
	ACLs     []MapEdge `json:"acls"`
	Reactors []MapEdge `json:"reactors"`
}

// Surface is the public surface of the named contexts.
func Surface(info *sema.Info, contexts []string) []SurfaceContext {
	var out []SurfaceContext
	for _, cx := range contexts {
		sc := SurfaceContext{Name: cx}
		for _, d := range info.DeclList {
			if d.Context != cx || d.Kind.IsUI() {
				continue
			}
			for _, m := range d.Methods {
				sm := SurfaceMethod{Type: d.Short, Signature: signature(m), Doc: firstLine(memberText(m.Node))}
				switch {
				case m.Kind == types.Command && m.Public():
					sc.Commands = append(sc.Commands, sm)
				case m.Kind == types.Query && m.Public():
					sc.Queries = append(sc.Queries, sm)
				case m.Kind == types.Event && !strings.HasPrefix(m.Name, "_"):
					sc.Events = append(sc.Events, sm)
				case m.Kind == types.Error:
					sc.Errors = append(sc.Errors, sm)
				}
			}
		}
		m := BuildMapEdges(info)
		for _, e := range m {
			if e.To == cx {
				sc.ACLs = append(sc.ACLs, e)
			}
			if e.From == cx && len(e.Events) > 0 {
				sc.Reactors = append(sc.Reactors, e)
			}
		}
		out = append(out, sc)
	}
	return out
}

// BuildMapEdges are the model's ACL edges.
func BuildMapEdges(info *sema.Info) []MapEdge {
	return BuildMap(&module.Program{}, info).ACLs
}

// WriteSurface prints surfaces as text.
func WriteSurface(w io.Writer, cs []SurfaceContext) error {
	var b strings.Builder
	list := func(title string, ms []SurfaceMethod) {
		if len(ms) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n### %s\n", title)
		for _, m := range ms {
			fmt.Fprintf(&b, "- %s.%s", m.Type, m.Signature)
			if m.Doc != "" {
				fmt.Fprintf(&b, " — %s", m.Doc)
			}
			b.WriteString("\n")
		}
	}
	for _, c := range cs {
		fmt.Fprintf(&b, "## %s\n", c.Name)
		list("Commands", c.Commands)
		list("Queries", c.Queries)
		list("Events", c.Events)
		list("Errors", c.Errors)
		if len(c.ACLs) > 0 {
			b.WriteString("\n### Its ACLs\n")
			for _, e := range c.ACLs {
				fmt.Fprintf(&b, "- from %s: on %s; actors %s\n", e.From, strings.Join(e.Events, ", "), strings.Join(e.Actors, ", "))
			}
		}
		if len(c.Reactors) > 0 {
			b.WriteString("\n### Who reacts to its events\n")
			for _, e := range c.Reactors {
				fmt.Fprintf(&b, "- %s: on %s\n", e.To, strings.Join(e.Events, ", "))
			}
		}
		b.WriteString("\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// ContextFiles are the files of a context: its sources, tests and the
// extensions that touch it, relative to the module.
func ContextFiles(p *module.Program, cx string) []string {
	var out []string
	for _, f := range p.Files {
		if f.Context == cx && f.Dep == "" {
			out = append(out, f.Rel)
		}
	}
	sort.Strings(out)
	return out
}

// FindHit is a declaration or a member that matched a search.
type FindHit struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Doc   string `json:"doc,omitempty"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
	Score int    `json:"score"`
}

// Find searches the model by name and by its texts — titles, @mcp
// descriptions and documentation comments: each word of the text found
// counts, a name's match more.
func Find(p *module.Program, info *sema.Info, text string, limit int) []FindHit {
	words := strings.Fields(strings.ToLower(text))
	if len(words) == 0 {
		return nil
	}
	stems := make([]string, len(words))
	for i, w := range words {
		stems[i] = stem(w)
	}
	// Each word found counts, in the name more; a hit with more of the
	// words ranks above one with a single word many times.
	score := func(name, doc string) int {
		n, d, s, hit := strings.ToLower(name), strings.ToLower(doc), 0, 0
		for i, w := range words {
			in := false
			if strings.Contains(n, w) || strings.Contains(n, stems[i]) {
				s += 3
				in = true
			}
			if strings.Contains(d, w) || strings.Contains(d, stems[i]) {
				s++
				in = true
			}
			if in {
				hit++
			}
		}
		if s == 0 {
			return 0
		}
		return s + 4*(hit-1)
	}
	file := func(n ast.Node) (string, int) {
		if n == nil {
			return "", 0
		}
		if f := p.FileAt(n.Pos()); f != nil {
			return f.Rel, f.Src.Line(n.Pos())
		}
		return "", 0
	}
	var hits []FindHit
	for _, d := range info.DeclList {
		doc := docText(d.Node)
		if s := score(d.Name, doc); s > 0 {
			f, l := file(d.Node)
			hits = append(hits, FindHit{Name: d.Name, Kind: d.Kind.String(), Doc: firstLine(doc), File: f, Line: l, Score: s})
		}
		for _, m := range d.Methods {
			mdoc := memberText(m.Node) + " " + sema.Title(m)
			if s := score(m.Name, mdoc); s > 0 {
				f, l := file(m.Node)
				hits = append(hits, FindHit{Name: d.Name + "." + m.Name, Kind: m.Kind.String(), Doc: firstLine(memberText(m.Node)), File: f, Line: l, Score: s})
			}
		}
		for _, v := range d.Fields {
			if v.Node == nil {
				continue
			}
			if s := score(v.Name, ""); s > 0 {
				f, l := file(v.Node)
				hits = append(hits, FindHit{Name: d.Name + "." + v.Name, Kind: "field", File: f, Line: l, Score: s - 1})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Name < hits[j].Name
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// stem is a word without its usual ending, so that approve finds
// approval and approved: "approv".
func stem(w string) string {
	for _, suf := range []string{"ations", "ation", "ings", "ing", "als", "al", "ions", "ion", "ed", "es", "e", "s"} {
		if strings.HasSuffix(w, suf) && len(w)-len(suf) >= 4 {
			return w[:len(w)-len(suf)]
		}
	}
	return w
}

// Callers are the commands, reactions and rules that call a command
// (Type.Command), with the nested calls of their own.
func Callers(info *sema.Info, name string) []string {
	var out []string
	for _, mb := range Members(info) {
		for _, e := range Effects(info, mb.Body) {
			if e.Kind == EffCommand && e.Name() == name {
				out = append(out, mb.Name())
				break
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// TestsOf are the tests whose steps name a type or a method (Type or
// Type.member), by their name and file.
func TestsOf(p *module.Program, name string) []string {
	short := name
	if i := strings.LastIndex(name, "."); i >= 0 {
		short = name[i+1:]
	}
	var out []string
	for _, d := range p.Decls {
		t, ok := d.(*ast.TestDecl)
		if !ok || t.Name == nil {
			continue
		}
		f := p.FileAt(t.Pos())
		if f == nil {
			continue
		}
		body := string(f.Src.Source()[f.Src.Offset(t.Pos()):f.Src.Offset(t.End())])
		if strings.Contains(body, short) {
			out = append(out, strings.Trim(t.Name.Value, `"`)+" ("+f.Rel+")")
		}
	}
	sort.Strings(out)
	return out
}

func signature(m *types.Method) string {
	var ps []string
	for _, p := range m.Params {
		if strings.HasPrefix(p.Name, "_") {
			continue
		}
		ps = append(ps, p.Name+" "+p.Type.String())
	}
	s := m.Name + "(" + strings.Join(ps, ", ") + ")"
	if m.Result != nil {
		if _, void := m.Result.(*types.Void); !void {
			s += " " + m.Result.String()
		}
	}
	return s
}

// docText is a declaration's documentation as text.
func docText(d ast.Decl) string { return declDoc(d).Text() }

// memberText is a member's description for an agent: its @mcp one, else
// its documentation.
func memberText(n ast.Member) string {
	switch m := n.(type) {
	case *ast.CommandDecl:
		if d := m.MCP.Description(); d != "" {
			return d
		}
	case *ast.QueryDecl:
		if d := m.MCP.Description(); d != "" {
			return d
		}
	}
	return memberDoc(n).Text()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\n"); i >= 0 {
		s = s[:i]
	}
	return s
}

func names(ids []*ast.Ident) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.Name
	}
	return out
}
