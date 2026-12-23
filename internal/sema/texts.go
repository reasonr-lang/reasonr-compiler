package sema

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/std"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// UI texts (RFC §22.11): layout strings in the app's base language and
// texts blocks with keys that are paths to model names and nodes.

// Text is a text in a language.
type Text struct {
	Lang  string
	Key   string
	Value string   // the text with {parameter} placeholders
	Node  ast.Node // *ast.TextEntry or a layout string
	// Layout: a layout string rather than a texts block.
	Layout bool
	// At is the screen or app a layout string is of: its context or app
	// decides the translations, also when the string comes from a pattern
	// declared elsewhere (plan 0060); nil — Node's.
	At ast.Node
}

var (
	textKeyName     = "the model has no %q"
	textKeyMember   = "%s has no %q"
	textKeyNode     = "%s has no node %q"
	textKeyScreen   = "no screen or app %q"
	textKeyRuntime  = "the runtime has no text %q"
	textKeyDup      = "text %q in language %s is already given"
	textPlaceholder = "placeholder {%s}: %s has no such parameter"
	textNoSubst     = "placeholders are only allowed in texts of errors, notifications and events: {%s}"
	textSubstExpr   = "a placeholder is a parameter name: {name}"
	textFormatCode  = "a plural or a select form is written in a text or a @title, not in code"
	textFormatBad   = "{%s, %s}: %s"
	textFormatType  = "{%s, %s}: %s is %s, not a number"
)

func (u *UI) addText(t *Text) bool {
	m := u.Texts[t.Lang]
	if m == nil {
		m = map[string]*Text{}
		u.Texts[t.Lang] = m
	}
	if m[t.Key] != nil {
		return false
	}
	m[t.Key] = t
	return true
}

// checkTexts collects layout strings, checks texts blocks and warns about
// texts without a translation (W1303).
func (c *checker) checkTexts(u *UI) {
	// The @title of an error, a notification or an event is its text when
	// no texts block gives one.
	for _, d := range c.info.Decls {
		for _, m := range d.Methods {
			// A field and a member of one name share the key of their texts:
			// a translation of one is read for the other (W1306).
			if f := d.Field(m.Name); f != nil && m.Node != nil && !strings.HasPrefix(m.Name, "_") {
				if id := memberNameIdent(m.Node); id != nil && id.NamePos.IsValid() {
					c.bag.Add(diag.W1306, rangeOf(id), d.Short, m.Name, d.Name+"."+m.Name)
				}
			}
			if m.Kind != types.Error && m.Kind != types.Notification && m.Kind != types.Event {
				continue
			}
			if t := TitleTemplate(memberTitle(m.Node)); t != "" {
				u.Titles[d.Name+"."+m.Name] = t
			}
		}
	}
	for _, a := range u.Apps {
		lang := a.Language
		if t := a.Node.Title; t != nil {
			u.addText(&Text{Lang: lang, Key: a.Name, Value: t.Value, Node: t, Layout: true})
		}
		layoutTexts(u, lang, a.Name, a.Node, a.Nodes)
		for _, s := range a.Screens {
			if t := s.Node.Title; t != nil {
				u.addText(&Text{Lang: lang, Key: s.Name, Value: t.Value, Node: t, Layout: true})
			}
			layoutTexts(u, lang, s.Name, s.Node, s.Nodes)
		}
	}
	for _, d := range c.prog.Decls {
		td, ok := d.(*ast.TextsDecl)
		if !ok {
			continue
		}
		lang := td.Lang.Name
		for _, e := range td.Entries {
			params, allowed, key, ok := c.textKey(u, e.Key)
			if !ok {
				continue
			}
			value := c.textValue(e, params, allowed)
			if !u.addText(&Text{Lang: lang, Key: key, Value: value, Node: e}) {
				c.bag.Add(diag.E0713, rangeOf(e.Key), diag.Message{Format: textKeyDup, Args: []any{key, lang}}).
					Note(rangeOf(u.Texts[lang][key].Node), noteDeclared)
			}
		}
	}
	c.translations(u)
}

func layoutTexts(u *UI, lang, owner string, at ast.Node, nodes []*Node) {
	for _, n := range nodes {
		if n.Label != "" && n.Key != "" {
			var lit ast.Node = n.AST
			switch x := n.AST.(type) {
			case *ast.PrimNode:
				lit = x.Label
			case *ast.FieldNode:
				lit = x.Label
			}
			u.addText(&Text{Lang: lang, Key: owner + ":" + n.Key, Value: n.Label, Node: lit, Layout: true, At: at})
		}
		layoutTexts(u, lang, owner, at, n.Children)
	}
}

// translations warns about texts of the apps' base languages that are
// missing from the model's other languages: in a project, from those a
// text's context or app is translated into (has a texts block of), so an
// app translated alone warns of its own texts only.
func (c *checker) translations(u *UI) {
	var langs []string
	for lang := range u.Texts {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	base := map[string]bool{}
	for _, a := range u.Apps {
		base[a.Language] = true
	}
	partOf, translated := c.textParts()
	var missing []*Text
	var to []string
	for _, b := range langs {
		if !base[b] {
			continue
		}
		for _, l := range langs {
			if l == b || !c.hasTextsBlock(l) {
				continue
			}
			for _, t := range u.Texts[b] {
				if _, ok := std.RuntimeTexts()[l][t.Key]; ok {
					continue // the runtime's own text in that language
				}
				at := t.Node
				if t.At != nil {
					at = t.At
				}
				if part, ok := partOf(at); ok && part != "" && !translated[part][l] {
					continue // the text's context or app is not translated into l
				}
				if u.Texts[l][t.Key] == nil {
					missing = append(missing, t)
					to = append(to, l)
				}
			}
		}
	}
	for i, t := range missing {
		c.bag.Add(diag.W1303, rangeOf(t.Node), t.Key, to[i], to[i])
	}
	// A language the runtime has no texts in: the project gives them.
	all := std.RuntimeTexts()["en"]
	for _, l := range langs {
		if base[l] && len(langs) == 1 || std.RuntimeTexts()[l] != nil {
			continue
		}
		n := 0
		for k := range all {
			if u.Texts[l][k] == nil {
				n++
			}
		}
		if n > 0 {
			if td := c.textsBlock(l); td != nil {
				c.bag.Add(diag.W1304, rangeOf(td.Lang), l, n, len(all), l, l)
			}
		}
	}
}

// textParts finds a node's project part — a context or an app, "" for a
// flat module or another part — and the languages each part has texts
// blocks of.
func (c *checker) textParts() (func(ast.Node) (string, bool), map[string]map[string]bool) {
	type span struct {
		from, to source.Pos
		part     string
	}
	var spans []span
	translated := map[string]map[string]bool{}
	if c.prog != nil {
		for _, f := range c.prog.Files {
			part := ""
			switch {
			case f.Context != "":
				part = "context " + f.Context
			case f.App != "":
				part = "app " + f.App
			}
			spans = append(spans, span{f.AST.Pos(), f.AST.End(), part})
			for _, d := range f.AST.Decls {
				if td, ok := d.(*ast.TextsDecl); ok && part != "" {
					if translated[part] == nil {
						translated[part] = map[string]bool{}
					}
					translated[part][td.Lang.Name] = true
				}
			}
		}
	}
	return func(n ast.Node) (string, bool) {
		if n == nil {
			return "", false
		}
		p := n.Pos()
		for _, s := range spans {
			if s.from <= p && p <= s.to {
				return s.part, true
			}
		}
		return "", false
	}, translated
}

// textsBlock is the first texts block of a language, or nil.
func (c *checker) textsBlock(lang string) *ast.TextsDecl {
	for _, d := range c.prog.Decls {
		if td, ok := d.(*ast.TextsDecl); ok && td.Lang.Name == lang {
			return td
		}
	}
	return nil
}

func (c *checker) hasTextsBlock(lang string) bool {
	for _, d := range c.prog.Decls {
		if td, ok := d.(*ast.TextsDecl); ok && td.Lang.Name == lang {
			return true
		}
	}
	return false
}

// textKey checks a text key. It returns the parameters for placeholders
// (for errors and notifications), the key in full names
// (Ordering.Order.Cancel, Ordering.AdminOrder:Order.Edit) and ok == false
// if there is no key.
func (c *checker) textKey(u *UI, k *ast.TextKey) (params []*types.Var, allowed bool, key string, ok bool) {
	elems := k.Path.Elems
	if k.IsNode() {
		owner := k.Path.String()
		var nodes []*Node
		if s := u.find(k.Path, owner); s != nil {
			nodes, owner = s.Nodes, s.Name
		} else if a := u.apps[owner]; a != nil && len(elems) == 1 {
			nodes = a.Nodes
		} else {
			c.bag.Add(diag.E0713, rangeOf(k.Path), diag.Message{Format: textKeyScreen, Args: []any{owner}})
			return nil, false, "", false
		}
		want := k.Node.String()
		if k.N != nil && k.Number() > 1 {
			want += "#" + k.N.Raw
		}
		var keys []string
		if findKey(nodes, want, &keys) {
			return nil, false, owner + ":" + want, true
		}
		d := c.bag.Add(diag.E0713, rangeOf(k), diag.Message{Format: textKeyNode, Args: []any{owner, want}})
		if s := closest(want, keys); s != "" {
			d.Hint(hintDidYouMean, s)
		}
		return nil, false, "", false
	}
	if elems[0].Name == "ui" && len(elems) > 1 {
		return runtimeKey(c, k)
	}
	d, used := c.lookupPrefix(k.Path, names(elems))
	if d == nil {
		if a := u.apps[elems[0].Name]; a != nil && len(elems) == 1 {
			return nil, false, a.Name, true
		}
	}
	if d == nil || d.Kind == types.PrimitiveDecl {
		c.bag.Add(diag.E0713, rangeOf(elems[0]), diag.Message{Format: textKeyName, Args: []any{elems[0].Name}})
		return nil, false, "", false
	}
	rest := elems[used:]
	keyOf := func(owner *types.Decl) string {
		return owner.Name + strings.TrimPrefix(k.Path.String(), strings.Join(names(elems[:used]), "."))
	}
	if len(rest) == 0 {
		// A screen's title names what its base title names: {name} of its data.
		var title string
		switch n := d.Node.(type) {
		case *ast.ScreenDecl:
			if n.Title != nil {
				title = n.Title.Value
			}
		case *ast.SectionDecl:
			switch t := n.Title.(type) {
			case *ast.BasicLit:
				title = t.Value
			case *ast.InterpString:
				for _, part := range t.Parts {
					if id, ok := part.X.(*ast.Ident); ok {
						title += "{" + id.Name + "}"
					}
				}
			}
		}
		for _, m := range screenTitleNames.FindAllStringSubmatch(title, -1) {
			params = append(params, &types.Var{Name: m[1], Type: tString})
		}
		if len(params) > 0 {
			return params, true, keyOf(d), true
		}
		return nil, false, keyOf(d), true
	}
	name := rest[0].Name
	var m *types.Method
	switch {
	case len(rest) > 2:
	case d.Field(name) != nil && len(rest) == 1, d.Value(name) != nil && len(rest) == 1:
		return nil, false, keyOf(d), true
	case d.Kind == types.ScreenDecl && len(rest) == 1:
		for _, p := range d.Params {
			if p.Name == name {
				return nil, false, keyOf(d), true
			}
		}
	default:
		d, m, _ = c.entityMethod(d, name, k.Path)
	}
	if m != nil && m.Kind != types.Rule && m.Kind != types.ValueMethod {
		if len(rest) == 1 {
			allowed = m.Kind == types.Error || m.Kind == types.Notification || m.Kind == types.Event
			return m.Params, allowed, keyOf(d), true
		}
		for _, p := range m.Params {
			if p.Name == rest[1].Name {
				return nil, false, keyOf(d), true
			}
		}
		c.bag.Add(diag.E0713, rangeOf(rest[1]), diag.Message{Format: textKeyMember, Args: []any{d.Short + "." + m.Name, rest[1].Name}})
		return nil, false, "", false
	}
	c.bag.Add(diag.E0713, rangeOf(rest[0]), diag.Message{Format: textKeyMember, Args: []any{d.Short, names2(rest)}})
	return nil, false, "", false
}

// screenTitleNames are the {name} placeholders of a screen's title.
var screenTitleNames = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// runtimeKey is a key of the runtime's own texts (plan 0053, U1): ui and
// a name of std/runtime.rr, its placeholders the base text's.
func runtimeKey(c *checker, k *ast.TextKey) (params []*types.Var, allowed bool, key string, ok bool) {
	key = k.Path.String()
	base, ok := std.RuntimeTexts()["en"][key]
	if !ok {
		var keys []string
		for k := range std.RuntimeTexts()["en"] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		d := c.bag.Add(diag.E0713, rangeOf(k.Path), diag.Message{Format: textKeyRuntime, Args: []any{key}})
		if s := closest(key, keys); s != "" {
			d.Hint(hintDidYouMean, s)
		}
		return nil, false, "", false
	}
	for _, m := range icuNames.FindAllStringSubmatch(base, -1) {
		params = append(params, &types.Var{Name: m[1], Type: tString})
	}
	for i := 0; i < len(base); i++ {
		if base[i] == '{' {
			if j := icuClose(base, i); j > 0 {
				if name, rest, ok := strings.Cut(base[i+1:j], ","); ok {
					for _, n := range append(ICUParams(rest), strings.TrimSpace(name)) {
						params = append(params, &types.Var{Name: n, Type: tString})
					}
				}
				i = j
			}
		}
	}
	return params, true, key, true
}

func names2(ids []*ast.Ident) string { return strings.Join(names(ids), ".") }

func findKey(nodes []*Node, want string, keys *[]string) bool {
	for _, n := range nodes {
		if n.Key != "" {
			if n.Key == want {
				return true
			}
			*keys = append(*keys, n.Key)
		}
		if findKey(n.Children, want, keys) {
			return true
		}
	}
	return false
}

// textValue checks {parameter} placeholders and returns the text.
func (c *checker) textValue(e *ast.TextEntry, params []*types.Var, allowed bool) string {
	return c.template(e.Value, params, allowed, e.Key.Path.String())
}

// checkTitle checks the placeholders of a member's @title: each is a
// parameter of the member owner.name.
func (c *checker) checkTitle(m ast.Member, params []*types.Var, owner string) {
	if x := memberTitle(m); x != nil {
		c.template(x, params, true, owner)
	}
}

// memberTitle is the @title of a command, an event, an error or a
// notification; nil for none or another member.
func memberTitle(m ast.Node) ast.Expr {
	switch m := m.(type) {
	case *ast.CommandDecl:
		return m.Title
	case *ast.EventDecl:
		return m.Title
	case *ast.ErrorDecl:
		return m.Title
	case *ast.NotificationDecl:
		return m.Title
	}
	return nil
}

// Title is the @title of a method as a template, its parameters in braces;
// "" when the method has none.
func Title(m *types.Method) string { return TitleTemplate(memberTitle(m.Node)) }

// TitleTemplate is a text with its placeholders written as {name}.
func TitleTemplate(x ast.Expr) string {
	switch v := x.(type) {
	case *ast.BasicLit:
		return v.Value
	case *ast.InterpString:
		var b strings.Builder
		for _, part := range v.Parts {
			if id, ok := part.X.(*ast.Ident); ok && part.Format != "" {
				b.WriteString("{" + id.Name + ", " + part.Format + "}")
			} else if ok {
				b.WriteString("{" + id.Name + "}")
			} else {
				b.WriteString(part.Text)
			}
		}
		return b.String()
	}
	return ""
}

// template checks the {parameter} placeholders of a text and returns it.
func (c *checker) template(x ast.Expr, params []*types.Var, allowed bool, owner string) string {
	switch v := x.(type) {
	case *ast.BasicLit:
		return v.Value
	case *ast.InterpString:
		var b strings.Builder
		for _, part := range v.Parts {
			if part.X == nil {
				b.WriteString(part.Text)
				continue
			}
			id, ok := part.X.(*ast.Ident)
			switch {
			case !ok:
				c.bag.Add(diag.E0714, rangeOf(part.X), textSubstExpr)
				continue
			case !allowed:
				c.bag.Add(diag.E0714, rangeOf(id), diag.Message{Format: textNoSubst, Args: []any{id.Name}})
			default:
				var found *types.Var
				for _, p := range params {
					if p.Name == id.Name {
						found = p
					}
				}
				if found == nil {
					c.bag.Add(diag.E0714, rangeOf(id), diag.Message{Format: textPlaceholder, Args: []any{id.Name, owner}})
				} else if part.Format != "" {
					kind, _, _ := strings.Cut(part.Format, ",")
					if (kind == "plural" || kind == "selectordinal") && !isNumeric(found.Type) {
						c.bag.Add(diag.E0714, rangeOf(id), diag.Message{Format: textFormatType, Args: []any{id.Name, kind, id.Name, found.Type.String()}})
					}
				}
			}
			if part.Format != "" {
				kind, _, _ := strings.Cut(part.Format, ",")
				if err := CheckICU(part.Format); err != "" {
					c.bag.Add(diag.E0714, rangeOf(id), diag.Message{Format: textFormatBad, Args: []any{id.Name, strings.TrimSpace(kind), err}})
				}
				// The parameters the cases name.
				for _, name := range ICUParams(part.Format) {
					if !slices.ContainsFunc(params, func(p *types.Var) bool { return p.Name == name }) {
						c.bag.Add(diag.E0714, rangeOf(id), diag.Message{Format: textPlaceholder, Args: []any{name, owner}})
					}
				}
				b.WriteString("{" + id.Name + ", " + part.Format + "}")
				continue
			}
			b.WriteString("{" + id.Name + "}")
		}
		return b.String()
	}
	return ""
}

// icuNames finds the placeholders {name} of a text.
var icuNames = regexp.MustCompile(`\{\s*([A-Za-z_]\w*)\s*\}`)

// ICUParams are the parameters an ICU argument's cases name — {name} or
// {name, plural, …} in a case's text — format the rest after its name.
func ICUParams(format string) []string {
	var out []string
	_, rest, _ := strings.Cut(format, ",")
	for {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			return out
		}
		j := icuClose(rest, i)
		if j < 0 {
			return out
		}
		body := rest[i+1 : j]
		for k := 0; k < len(body); k++ {
			if body[k] != '{' {
				continue
			}
			e := icuClose(body, k)
			if e < 0 {
				break
			}
			name, more, nested := strings.Cut(body[k+1:e], ",")
			out = append(out, strings.TrimSpace(name))
			if nested {
				out = append(out, ICUParams(more)...)
			}
			k = e
		}
		rest = rest[j+1:]
	}
}

// icuClose is the index of the brace closing the one at i, or -1.
func icuClose(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// pluralKeys are the plural categories of CLDR; =N is an exact number.
var pluralKeys = map[string]bool{"zero": true, "one": true, "two": true, "few": true, "many": true, "other": true}

// CheckICU checks the rest of an ICU argument — "plural, one {# ride}
// other {# rides}" — and returns what is wrong, or "": its kind, its cases
// each with a text in braces, an "other" case, plural keys of CLDR or =N.
func CheckICU(format string) string {
	kind, rest, _ := strings.Cut(format, ",")
	kind = strings.TrimSpace(kind)
	rest = strings.TrimSpace(rest)
	if kind == "plural" || kind == "selectordinal" {
		if after, ok := strings.CutPrefix(rest, "offset:"); ok {
			after = strings.TrimLeft(after, " ")
			i := 0
			for i < len(after) && after[i] >= '0' && after[i] <= '9' {
				i++
			}
			if i == 0 {
				return "offset: takes a number"
			}
			rest = strings.TrimSpace(after[i:])
		}
	}
	other := false
	seen := map[string]bool{}
	for rest != "" {
		i := strings.IndexByte(rest, '{')
		if i <= 0 {
			return "a case is a key and its text in braces"
		}
		key := strings.TrimSpace(rest[:i])
		if strings.ContainsAny(key, " \t") {
			return fmt.Sprintf("%q is not one key", key)
		}
		switch {
		case kind == "select":
		case strings.HasPrefix(key, "="):
			if _, err := strconv.Atoi(key[1:]); err != nil {
				return fmt.Sprintf("%s: an exact case is = and a number", key)
			}
		case !pluralKeys[key]:
			return fmt.Sprintf("%s is not a plural category: zero, one, two, few, many, other or =N", key)
		}
		if seen[key] {
			return fmt.Sprintf("the case %s is given twice", key)
		}
		seen[key] = true
		other = other || key == "other"
		depth, j := 0, i
		for ; j < len(rest); j++ {
			if rest[j] == '{' {
				depth++
			} else if rest[j] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j == len(rest) {
			return "a case's braces are not closed"
		}
		rest = strings.TrimSpace(rest[j+1:])
	}
	if !other {
		return "the case other is required"
	}
	return ""
}
