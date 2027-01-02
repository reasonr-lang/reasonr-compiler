package tools

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	uimodel "github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/token"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
	"github.com/reasonr-lang/reasonr-compiler/internal/uiview"
)

// Tests as readable scenarios (plan 0051, G7): each test said in words
// from the test and the model's own texts alone — deterministically, never
// paraphrased: the step's ## text where written, else the actor, the app
// and screen where a place calls the command, the command's title, the
// arguments by their labels; a check by its kind. It says exactly what the
// test checks.

// Scenario is a test in words.
type Scenario struct {
	Name    string `json:"name"`
	Context string `json:"context,omitempty"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	// Pending is the reason of a test marked @pending: checked, not run.
	Pending string         `json:"pending,omitempty"`
	Steps   []ScenarioStep `json:"steps"`
}

// ScenarioStep is a step: Given, When, Then or And, its words and line.
type ScenarioStep struct {
	Word string `json:"word"`
	Said string `json:"said"` // the word in the language asked
	Text string `json:"text"`
	Line int    `json:"line"`
}

// Unworded is a step said with a name the language has no text for: a
// command's or an argument's title, beside W1303's missing texts.
type Unworded struct {
	File, Name string
	Line       int
}

// glue are the words a scenario says around the model's own, by language:
// the model's texts say the rest.
var glue = map[string]map[string]string{
	"de": {
		"Given": "Angenommen", "When": "Wenn", "Then": "Dann", "And": "Und",
		"the system": "das System", "the %s": "%s", "reads": "liest", "shows": "zeigt", "contains a row with": "enthält eine Zeile mit",
		"has no row with": "hat keine Zeile mit", "it fails": "es scheitert", "is sent": "wird gesendet", "to": "an", "the result": "das Ergebnis",
		"the system asks %s to": "das System bittet %s:", "time moves": "die Zeit vergeht um", "meanwhile": "währenddessen", "in": "in", "as": "als",
		"of": "von", "a": "einem", "never": "nie", "%s times": "%s-mal",
	},
}

type wording struct {
	p     *module.Program
	info  *sema.Info
	ui    *uimodel.UI
	lang  string
	texts map[string]string
	miss  []Unworded
	file  *module.File
}

// Scenarios are the module's tests in words, in the language lang ("" —
// the model's own).
func Scenarios(p *module.Program, info *sema.Info, ui *uimodel.UI, lang string) ([]Scenario, []Unworded) {
	w := &wording{p: p, info: info, ui: ui, lang: lang}
	if ui != nil && lang != "" {
		w.texts = ui.Texts[lang]
	}
	var out []Scenario
	for _, d := range p.Decls {
		t, ok := d.(*ast.TestDecl)
		if !ok || t.Demo || t.Name == nil {
			continue
		}
		f := p.FileAt(t.Pos())
		if f == nil || f.Dep != "" || f.Perf {
			continue // a load test is no scenario
		}
		w.file = f
		name, err := strconv.Unquote(t.Name.Value)
		if err != nil {
			name = strings.Trim(t.Name.Value, `"`)
		}
		sc := Scenario{Name: name, Context: f.Context, File: f.Rel, Line: f.Src.Line(t.Pos())}
		if t.Pending != nil {
			sc.Pending = t.Pending.Value
		}
		add := func(word, text string, at ast.Node) {
			if text == "" {
				return
			}
			if w.lastWord(sc) == word {
				word = "And"
			}
			sc.Steps = append(sc.Steps, ScenarioStep{Word: word, Text: text, Line: f.Src.Line(at.Pos())})
			sc.Steps[len(sc.Steps)-1].Said = w.g(word)
		}
		if t.Given != nil {
			for _, s := range t.Given.Steps {
				add("Given", w.step(s), s)
			}
		}
		if t.When != nil {
			for _, s := range t.When.Steps {
				add("When", w.step(s), s)
			}
		}
		if t.Then != nil {
			for _, it := range t.Then.Items {
				add("Then", w.check(it), it)
			}
		}
		out = append(out, sc)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, w.miss
}

// lastWord is the word the last And continues.
func (w *wording) lastWord(sc Scenario) string {
	for i := len(sc.Steps) - 1; i >= 0; i-- {
		if sc.Steps[i].Word != "And" {
			return sc.Steps[i].Word
		}
	}
	return ""
}

// g is a glue phrase in the language asked.
func (w *wording) g(phrase string) string {
	if t, ok := glue[w.lang][phrase]; ok {
		return t
	}
	return phrase
}

// text is a key's text in the language asked, else fallback; a missing
// one is noted.
func (w *wording) text(key, fallback string, at ast.Node) string {
	if t, ok := w.texts[key]; ok && t != "" {
		return t
	}
	if w.lang != "" && w.texts != nil {
		w.miss = append(w.miss, Unworded{File: w.file.Rel, Line: w.file.Src.Line(at.Pos()), Name: key})
	}
	return fallback
}

// step says a given or when step.
func (w *wording) step(s ast.TestStep) string {
	switch s := s.(type) {
	case *ast.TestCall:
		if doc := docIn(s.Doc.Text(), w.lang); doc != "" {
			return doc
		}
		return w.call(s)
	case *ast.TimeOffset:
		return w.g("time moves") + " " + w.src(s.Duration)
	case *ast.Meanwhile:
		var parts []string
		for _, x := range s.Steps {
			if t := w.step(x); t != "" {
				parts = append(parts, t)
			}
		}
		return w.g("meanwhile") + ", " + strings.Join(parts, "; ")
	case *ast.TestStmt:
		if _, ok := s.Stmt.(*ast.LetStmt); ok {
			return "" // a test's names: said by the steps that use them
		}
		return "`" + w.src(s.Stmt) + "`"
	}
	return ""
}

// call says a command or a query step: who, where, what, with which values.
func (w *wording) call(tc *ast.TestCall) string {
	call, _ := tc.Call.(*ast.CallExpr)
	if call == nil {
		return "`" + w.src(tc.Call) + "`"
	}
	c := w.info.Calls[call]
	if c == nil || c.Method == nil || c.Decl == nil {
		return "`" + w.src(tc.Call) + "`"
	}
	who := w.who(tc)
	key := c.Decl.Name + "." + c.Method.Name
	said := map[string]bool{}
	title := w.titleOf(w.text(key, sema.Title(c.Method), tc), c.Method, call, said)
	var b strings.Builder
	b.WriteString(who)
	if c.Method.Kind == types.Command {
		if place := w.place(c.Decl.Name, c.Method.Name, tc); place != "" {
			b.WriteString(", " + w.g("in") + " **" + place + "**,")
		}
		if w.lang == "" || w.lang == "en" {
			title = thirdPerson(lowerFirst(title))
		}
		b.WriteString(" " + title)
	} else {
		b.WriteString(" " + w.g("reads") + " " + lowerFirst(title))
	}
	if args := w.args(key, c.Method, call.Args, said); args != "" {
		b.WriteString(": " + args)
	}
	return b.String()
}

// titleOf is a method's title with its placeholders as the call gives
// them, else its name in words.
func (w *wording) titleOf(t string, m *types.Method, call *ast.CallExpr, said map[string]bool) string {
	if t == "" {
		return uiview.Humanize(m.Name)
	}
	if call.Args != nil {
		for _, a := range call.Args.Args {
			if a.Name != nil && strings.Contains(t, "{"+a.Name.Name+"}") {
				t = strings.ReplaceAll(t, "{"+a.Name.Name+"}", w.value(a.Value))
				said[a.Name.Name] = true
			}
		}
	}
	return t
}

// args are the arguments by their labels.
func (w *wording) args(key string, m *types.Method, list *ast.ArgList, said map[string]bool) string {
	if list == nil {
		return ""
	}
	var parts []string
	for _, a := range list.Args {
		if a.Name == nil || strings.HasPrefix(a.Name.Name, "_") || said[a.Name.Name] {
			continue
		}
		label := w.text(key+"."+a.Name.Name, strings.ToLower(uiview.Humanize(a.Name.Name)), a.Name)
		parts = append(parts, label+" *"+w.value(a.Value)+"*")
	}
	return strings.Join(parts, ", ")
}

// value is a value as the test gives it: a string's text, an enum value's
// text, a name in words, a literal as written.
func (w *wording) value(x ast.Expr) string {
	switch v := x.(type) {
	case *ast.BasicLit:
		if v.Kind == token.STRING {
			return v.Value
		}
		return v.Raw
	case *ast.Ident:
		if v.Name == "none" {
			return "none"
		}
		return uiview.Humanize(v.Name)
	case *ast.SelectorExpr:
		if t, ok := w.info.Types[v].(*types.Enum); ok {
			return w.text(t.Decl.Name+"."+v.Sel.Name, v.Sel.Name, v)
		}
	}
	return w.src(x)
}

// who is the step's caller: a role, or an actor by the test's name for it.
func (w *wording) who(tc *ast.TestCall) string {
	if tc.As == nil {
		return w.g("the system")
	}
	name := tc.As.Name
	if _, ok := w.info.Roles[name]; ok {
		return fmt.Sprintf(w.g("the %s"), w.text("role."+name, strings.ToLower(uiview.Humanize(name)), tc))
	}
	s := uiview.Humanize(name)
	if acc, ok := w.info.TestAs[tc]; ok && acc.Actor != nil {
		s += " (" + strings.ToLower(uiview.Humanize(acc.Actor.Short)) + ")"
	}
	if tc.AsRole != nil {
		s += " " + w.g("as") + " " + strings.ToLower(uiview.Humanize(tc.AsRole.Name))
	}
	return s
}

// place is the app and screen where a place calls the command for the
// step's caller: App → Screen.
func (w *wording) place(typ, method string, tc *ast.TestCall) string {
	if w.ui == nil || tc.As == nil {
		return ""
	}
	actor := ""
	if acc, ok := w.info.TestAs[tc]; ok && acc.Actor != nil {
		actor = acc.Actor.Name
	}
	for _, app := range w.ui.Apps {
		in := false
		for _, a := range app.Actors {
			in = in || a == actor
		}
		for _, r := range app.Roles {
			in = in || r == tc.As.Name || tc.AsRole != nil && r == tc.AsRole.Name
		}
		if !in || app.Module != "" {
			continue
		}
		for _, p := range app.Places {
			if p.Type != typ || p.Method != method {
				continue
			}
			title := app.Title
			if title == "" {
				title = app.Name
			}
			if sc := w.ui.Screen(p.Screen); sc != nil {
				st := sc.Title
				if st == "" {
					st = uiview.Humanize(path.Ext("." + sc.Name)[1:])
				}
				return w.text(app.Name, title, tc) + " → " + w.text(sc.Name, st, tc)
			}
			return w.text(app.Name, title, tc)
		}
	}
	return ""
}

// check says a then item.
func (w *wording) check(it ast.ThenItem) string {
	switch t := it.(type) {
	case *ast.ThenMatches:
		what, row := w.g("the result"), ""
		if t.Call != nil {
			what = w.call(t.Call)
			row = w.rowType(t.Call)
		}
		verb := w.g(map[string]string{"": "shows", "contains": "contains a row with", "excludes": "has no row with"}[t.Form])
		return what + " — " + verb + ": " + w.fieldsOf(row, t.Fields)
	case *ast.ThenError:
		name := t.Name.Name
		text := w.text(w.errorMethod(name), w.errorTitle(name), t)
		s := w.g("it fails") + ": " + lowerFirst(text)
		if a := w.fields(t.Args); a != "" {
			s += " (" + a + ")"
		}
		return s
	case *ast.ThenNotification:
		s := w.text(w.notificationKey(t.Name.Name), uiview.Humanize(t.Name.Name), t) + " " + w.g("is sent")
		if t.To != nil {
			s += " " + w.g("to") + " " + w.value(t.To)
		}
		if a := w.fields(t.Args); a != "" {
			s += ": " + a
		}
		return s
	case *ast.ThenRequest:
		s := fmt.Sprintf(w.g("the system asks %s to"), t.System.Name) + " " + strings.ToLower(uiview.Humanize(t.Name.Name))
		if a := w.fields(t.Args); a != "" {
			s += ": " + a
		}
		return s
	case *ast.ThenEvent:
		s := uiview.Humanize(t.Name.Name)
		if t.Target != nil {
			s += " " + w.g("of") + " " + w.value(t.Target)
		} else {
			s += " " + w.g("of") + " " + w.g("a") + " " + t.Type.Name
		}
		if a := w.fields(t.Args); a != "" {
			s += ": " + a
		}
		switch {
		case t.Count == nil:
			return s
		case w.src(t.Count) == "0":
			return s + " — " + w.g("never")
		}
		return s + " — " + fmt.Sprintf(w.g("%s times"), w.src(t.Count))
	case *ast.ThenExpr:
		return "`" + w.src(t.X) + "`"
	}
	return ""
}

// rowType is the name of the value a query's check reads the fields of:
// its result's, or its rows'.
func (w *wording) rowType(tc *ast.TestCall) string {
	call, _ := tc.Call.(*ast.CallExpr)
	if call == nil {
		return ""
	}
	c := w.info.Calls[call]
	if c == nil || c.Method == nil || c.Method.Result == nil {
		return ""
	}
	t := c.Method.Result
	for {
		switch x := t.(type) {
		case *types.Page:
			t = x.Elem
			continue
		case *types.List:
			t = x.Elem
			continue
		case *types.Stream:
			t = x.Elem
			continue
		case *types.Value:
			return x.Decl.Name
		}
		return ""
	}
}

// fieldsOf are a check's fields by the labels of the value they are of.
func (w *wording) fieldsOf(row string, list *ast.ArgList) string {
	if list == nil || row == "" {
		return w.fields(list)
	}
	var parts []string
	for _, a := range list.Args {
		if a.Name == nil {
			parts = append(parts, "*"+w.value(a.Value)+"*")
			continue
		}
		label := w.text(row+"."+a.Name.Name, strings.ToLower(uiview.Humanize(a.Name.Name)), a.Name)
		parts = append(parts, label+" *"+w.value(a.Value)+"*")
	}
	return strings.Join(parts, ", ")
}

// fields are a check's fields and values.
func (w *wording) fields(list *ast.ArgList) string {
	if list == nil {
		return ""
	}
	var parts []string
	for _, a := range list.Args {
		if a.Name == nil {
			parts = append(parts, "*"+w.value(a.Value)+"*")
			continue
		}
		parts = append(parts, strings.ToLower(uiview.Humanize(a.Name.Name))+" *"+w.value(a.Value)+"*")
	}
	return strings.Join(parts, ", ")
}

// notificationKey is a notification's text key by its name.
func (w *wording) notificationKey(name string) string {
	for _, d := range w.info.DeclList {
		if m := d.Method(name); m != nil && m.Kind == types.Notification {
			return d.Name + "." + name
		}
	}
	return ""
}

// errorMethod is an error's text key by its name: the first type that
// declares it.
func (w *wording) errorMethod(name string) string {
	for _, d := range w.info.DeclList {
		if m := d.Method(name); m != nil && m.Kind == types.Error {
			return d.Name + "." + name
		}
	}
	return ""
}

func (w *wording) errorTitle(name string) string {
	for _, d := range w.info.DeclList {
		if m := d.Method(name); m != nil && m.Kind == types.Error {
			if t := sema.Title(m); t != "" {
				return t
			}
		}
	}
	return uiview.Humanize(name)
}

// src is a node's source text.
func (w *wording) src(n ast.Node) string {
	f := w.file.Src
	b := f.Source()
	from, to := f.Offset(n.Pos()), f.Offset(n.End())
	if from < 0 || to > len(b) || from > to {
		return ""
	}
	return strings.TrimSpace(string(b[from:to]))
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if len(r) > 1 && r[1] >= 'A' && r[1] <= 'Z' {
		return s // an acronym
	}
	if r[0] >= 'A' && r[0] <= 'Z' {
		r[0] += 'a' - 'A'
	}
	return string(r)
}

// WriteScenarios writes scenarios as Markdown (a section per bounded
// context, a contents list, the steps' source lines linked), Gherkin (a
// feature per test file) or JSON.
func WriteScenarios(out io.Writer, scs []Scenario, format string) error {
	switch format {
	case "json":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(scs)
	case "gherkin":
		var b strings.Builder
		file := ""
		for _, s := range scs {
			if s.File != file {
				if file != "" {
					b.WriteString("\n")
				}
				file = s.File
				fmt.Fprintf(&b, "Feature: %s\n", s.File)
			}
			fmt.Fprintf(&b, "\n  Scenario: %s\n", s.Name)
			for _, st := range s.Steps {
				fmt.Fprintf(&b, "    %s %s\n", st.Said, strings.ReplaceAll(st.Text, "*", ""))
			}
		}
		_, err := io.WriteString(out, b.String())
		return err
	}
	var b strings.Builder
	byCtx := map[string][]Scenario{}
	var ctxs []string
	for _, s := range scs {
		c := s.Context
		if c == "" {
			c = "The model"
		}
		if _, ok := byCtx[c]; !ok {
			ctxs = append(ctxs, c)
		}
		byCtx[c] = append(byCtx[c], s)
	}
	sort.Strings(ctxs)
	b.WriteString("# The scenarios of the tests\n\n")
	for _, c := range ctxs {
		fmt.Fprintf(&b, "- [%s](#%s) (%d)\n", c, strings.ToLower(c), len(byCtx[c]))
	}
	for _, c := range ctxs {
		fmt.Fprintf(&b, "\n## %s\n", c)
		for _, s := range byCtx[c] {
			fmt.Fprintf(&b, "\n### %s\n\n", s.Name)
			for _, st := range s.Steps {
				fmt.Fprintf(&b, "*%s* %s ([%d](%s#L%d))  \n", st.Said, st.Text, st.Line, s.File, st.Line)
			}
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// thirdPerson puts a title's first word, an imperative, in the third
// person: add the region → adds the region; a title that is no verb's
// stays.
func thirdPerson(s string) string {
	word, rest, _ := strings.Cut(s, " ")
	if word == "" || strings.ToLower(word) != word || !verbs[word] {
		return s
	}
	switch {
	case strings.HasSuffix(word, "s") || strings.HasSuffix(word, "sh") || strings.HasSuffix(word, "ch") || strings.HasSuffix(word, "x") || strings.HasSuffix(word, "o"):
		word += "es"
	case strings.HasSuffix(word, "y") && len(word) > 1 && !strings.ContainsRune("aeiou", rune(word[len(word)-2])):
		word = word[:len(word)-1] + "ies"
	default:
		word += "s"
	}
	if rest == "" {
		return word
	}
	return word + " " + rest
}

// verbs are the imperatives titles begin with.
var verbs = map[string]bool{}

func init() {
	for _, v := range strings.Fields(`accept add answer apply approve archive arrive ask assign attach block book buy call cancel change charge check
		choose claim close complete confirm configure correct create credit debit decline define delete deposit dial dismiss drop
		end enlist enroll enter fill finish forget give go grant hand hire invite join leave link lock locate log make mark move
		name note offer open order pay pick place post publish put quote rate record refund register reject release remove rename
		renew reopen report request reserve reset resume return revoke run save schedule search select send set settle share show
		sign start stop submit suspend switch take tell top transfer turn unblock unlock update upload use verify withdraw write`) {
		verbs[v] = true
	}
}

// docIn is a step's ## text in a language: the part after "[de]" for de,
// the text before any such mark for the model's own; one line.
func docIn(doc, lang string) string {
	parts := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(doc, "\n") {
		line = strings.TrimSpace(line)
		if len(line) > 4 && line[0] == '[' && line[3] == ']' {
			cur, line = line[1:3], strings.TrimSpace(line[4:])
		}
		if line != "" {
			parts[cur] = append(parts[cur], line)
		}
	}
	if text := parts[lang]; len(text) > 0 {
		return strings.Join(text, " ")
	}
	return strings.Join(parts[""], " ")
}
