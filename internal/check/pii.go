package check

import (
	"maps"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// PII tracks personal data flows (plan, §12.7): a value from a personal
// source goes only into a personal place with the same subject. Explicit
// flows are tracked: assignments and arguments. The result is the personal
// data map *PIIMap for reasonr sensitive.
var PII = &Analyzer{
	Name:  "pii",
	Doc:   "personal data goes only into personal places of the same subject",
	Codes: []diag.Code{"E0901", "E0902", "E0903", "E0904", "E0906", "E0908", "E0909", "W1020", "W1021", "W1022"},
	Run:   runPII,
}

// PIIMap is the personal data map of a model.
type PIIMap struct {
	Fields  []PersonalVar // personal fields
	Params  []PersonalVar // personal method parameters
	Flows   []Flow        // where personal values go
	Forgets []Forget      // where subjects are forgotten
	// Sites are the personal data subjects in the arguments of external
	// requests and notifications of commands and reactions (RFC §20.2,
	// rule 7): the engine encrypts these arguments with them in the outbox.
	Sites map[*ast.CallExpr][]SiteSubject
}

// SiteSubject is the personal data subject in a call argument: its id lies
// in the fields of self at Path (nil means the entity self itself), or, when
// Of is set, in the fields of the value or record Of at Path (a query's
// answer in prepare: the value names its subject, @sensitive(member)).
type SiteSubject struct {
	Arg     string // parameter name
	Subject *types.Decl
	Path    []string
	Of      ast.Expr
}

// PersonalVar is a personal field or parameter.
type PersonalVar struct {
	Owner   *types.Decl
	Method  *types.Method // for a parameter
	Var     *types.Var
	Subject *types.Decl // nil: any subject (an external request parameter)
}

// FlowKind is where a value goes.
type FlowKind uint8

const (
	FlowEvent        FlowKind = iota // an event argument
	FlowField                        // a field (in an event)
	FlowCommand                      // a command argument
	FlowRequest                      // an external system request argument
	FlowUpsert                       // a projection field
	FlowNotification                 // a notification argument
	FlowResult                       // a query result
)

// Flow is a personal data flow: in member Member of type In, a value with
// subjects Subjects goes into Target under name Name.
type Flow struct {
	In       *types.Decl
	Member   ast.Member
	Subjects []*types.Decl
	Kind     FlowKind
	Target   string // "Type.method" or a type (a field, a projection)
	Name     string // an argument or a field; "" for a query result
	Node     ast.Node
}

// Forget is a forget of a subject in a member.
type Forget struct {
	In      *types.Decl
	Member  ast.Member
	Subject *types.Decl
	Node    ast.Node
}

// origin is the personal data source of a value: the subject and the path
// to its id in the fields of self ("" is the entity itself). foreign: the
// value comes from a field of a record or a value (c.phone in a query,
// who.email of a query's answer) rather than from self; of is that record
// or value, when it is a name the call can read again, and path leads to
// the subject's id in its fields. subject nil: a personal place without a
// definite subject (an external request parameter).
type origin struct {
	subject *types.Decl
	path    string
	foreign bool
	of      ast.Expr
}

// label is the personal data sources of a value.
type label map[origin]bool

// subjects returns the subjects of a label.
func (l label) subjects() map[*types.Decl]bool {
	out := map[*types.Decl]bool{}
	for s := range l {
		out[s.subject] = true
	}
	return out
}

func (l label) add(o label) label {
	if len(o) == 0 {
		return l
	}
	if l == nil {
		l = label{}
	}
	for k := range o {
		l[k] = true
	}
	return l
}

func (l label) String() string {
	names := make([]string, 0, len(l))
	for d := range l.subjects() {
		if d != nil {
			names = append(names, d.Name)
		}
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

type piiPass struct {
	*Pass
	owners map[*ast.Param]*types.Decl // parameter → the type that owns the method
	locals map[ast.Node]label         // labels of local variables (by declaration)
	out    *PIIMap
	cur    member // the member being checked
	// calls are the queries each query calls: their answers' marked
	// fields are its own (plan 0054).
	calls map[ast.Node][]ast.Node
	// sensitive and freeText are, by query, the fields of its answer that
	// carry sensitive data and free text (Info.SensitiveResults and
	// FreeTextResults, once the bodies are joined).
	sensitive, freeText map[ast.Node][]string
}

// flow records the flow of a value with label l.
func (p *piiPass) flow(l label, kind FlowKind, target, name string, node ast.Node) {
	var subjects []*types.Decl
	for d := range l.subjects() {
		subjects = append(subjects, d)
	}
	sort.Slice(subjects, func(i, j int) bool { return subjects[i].Name < subjects[j].Name })
	p.out.Flows = append(p.out.Flows, Flow{In: p.cur.decl, Member: p.cur.node, Subjects: subjects, Kind: kind, Target: target, Name: name, Node: node})
}

func runPII(pass *Pass) any {
	p := &piiPass{Pass: pass, owners: map[*ast.Param]*types.Decl{}, locals: map[ast.Node]label{}, out: &PIIMap{Sites: map[*ast.CallExpr][]SiteSubject{}}}
	subjects := map[*types.Decl]bool{}
	for _, d := range pass.Info.DeclList {
		for _, f := range d.Fields {
			if f.Personal {
				subjects[p.fieldSubject(f)] = true
				p.optional(f.Node.(*ast.FieldDecl).Name, f.Type, d.Kind.HasID())
				p.out.Fields = append(p.out.Fields, PersonalVar{Owner: d, Var: f, Subject: p.fieldSubject(f)})
			}
		}
		for _, m := range d.Methods {
			for _, prm := range m.Params {
				if n, ok := prm.Node.(*ast.Param); ok {
					p.owners[n] = d
					if prm.Personal {
						subjects[p.paramSubject(prm)] = true
						p.optional(n.Name, prm.Type, m.Kind == types.Event)
						p.out.Params = append(p.out.Params, PersonalVar{Owner: d, Method: m, Var: prm, Subject: p.paramSubject(prm)})
					}
				}
			}
		}
	}
	// The bodies are labelled in parallel, in chunks of their own state,
	// joined in their order.
	ms := bodies(pass.Info)
	const chunk = 256
	parts := make([]*piiPass, (len(ms)+chunk-1)/chunk)
	var wg sync.WaitGroup
	next := make(chan int, len(parts))
	for i := range parts {
		next <- i
	}
	close(next)
	var crash panics
	for range min(runtime.GOMAXPROCS(0), len(parts)) {
		wg.Go(func() {
			defer crash.catch()
			for k := range next {
				q := &piiPass{Pass: &Pass{Program: pass.Program, Info: pass.Info, bag: &diag.Bag{}, results: pass.results}, owners: p.owners,
					locals: map[ast.Node]label{}, out: &PIIMap{Sites: map[*ast.CallExpr][]SiteSubject{}},
					calls: map[ast.Node][]ast.Node{}, sensitive: map[ast.Node][]string{}, freeText: map[ast.Node][]string{}}
				for _, m := range ms[k*chunk : min(len(ms), (k+1)*chunk)] {
					q.cur = m
					q.body(m, subjects)
				}
				parts[k] = q
			}
		})
	}
	wg.Wait()
	crash.raise()
	p.calls = map[ast.Node][]ast.Node{}
	for _, q := range parts {
		pass.bag.Append(q.bag.List()...)
		p.out.Flows = append(p.out.Flows, q.out.Flows...)
		p.out.Forgets = append(p.out.Forgets, q.out.Forgets...)
		maps.Copy(p.out.Sites, q.out.Sites)
		maps.Copy(p.calls, q.calls)
		if len(q.sensitive) > 0 {
			if p.Info.SensitiveResults == nil {
				p.Info.SensitiveResults = map[ast.Node][]string{}
			}
			maps.Copy(p.Info.SensitiveResults, q.sensitive)
		}
		if len(q.freeText) > 0 {
			if p.Info.FreeTextResults == nil {
				p.Info.FreeTextResults = map[ast.Node][]string{}
			}
			maps.Copy(p.Info.FreeTextResults, q.freeText)
		}
	}
	p.propagateResults()
	return p.out
}

// propagateResults gives a query the marked fields of the queries it
// calls, to a fixed point: a public query answering with a private one's.
func (p *piiPass) propagateResults() {
	for _, m := range []map[ast.Node][]string{p.Info.SensitiveResults, p.Info.FreeTextResults} {
		if m == nil {
			continue
		}
		for changed := true; changed; {
			changed = false
			for q, callees := range p.calls {
				for _, c := range callees {
					for _, f := range m[c] {
						if !slices.Contains(m[q], f) {
							m[q] = append(m[q], f)
							changed = true
						}
					}
				}
			}
		}
	}
}

// optional: personal fields and event parameters must be T? (E0904).
func (p *piiPass) optional(name *ast.Ident, t types.Type, must bool) {
	if !must || types.IsInvalid(t) {
		return
	}
	if _, ok := t.(*types.Optional); !ok {
		p.Report(diag.E0904, rangeOf(name), name.Name, t.String())
	}
}

// fieldSubject is the subject of a personal field: the entity itself or the
// entity whose identifier lies in the field from personal(...).
func (p *piiPass) fieldSubject(f *types.Var) *types.Decl {
	fd := f.Node.(*ast.FieldDecl)
	owner := p.Info.Owner[fd]
	return p.subject(owner, fd.Personal)
}

func (p *piiPass) paramSubject(v *types.Var) *types.Decl {
	n := v.Node.(*ast.Param)
	owner := p.owners[n]
	if n.Personal == nil {
		return owner
	}
	if owner != nil && owner.Kind == types.ExternalDecl && n.Personal.Subject == nil {
		return nil
	}
	return p.subject(owner, n.Personal)
}

func (p *piiPass) subject(owner *types.Decl, pers *ast.Personal) *types.Decl {
	if owner == nil || pers == nil || pers.Subject == nil {
		return owner
	}
	if t := pathType(owner, pers.Subject); t != nil {
		if id, ok := types.Unwrap(t).(*types.ID); ok {
			return id.Owner
		}
	}
	return owner
}

func (p *piiPass) body(m member, subjects map[*types.Decl]bool) {
	// A variable's label is the union of the labels of all its assignments
	// (flow-insensitive); iterate to a fixed point.
	for changed, i := true, 0; changed && i < 10; i++ {
		changed = false
		ast.Inspect(m.body, func(n ast.Node) bool {
			var name *ast.Ident
			var value ast.Expr
			switch s := n.(type) {
			case *ast.LetStmt:
				name, value = s.Name, s.Value
			case *ast.AssignStmt:
				name, _ = s.Target.(*ast.Ident)
				value = s.Value
			case *ast.ForStmt:
				name, value = s.Var, s.X
			}
			if name == nil {
				return true
			}
			o := p.Info.Uses[name]
			if o == nil || o.Kind != sema.ObjLocal {
				return true
			}
			l := p.label(value)
			before := len(p.locals[o.Node])
			p.locals[o.Node] = p.locals[o.Node].add(l)
			if len(p.locals[o.Node]) != before {
				changed = true
			}
			return true
		})
	}
	_, inEvent := m.node.(*ast.EventDecl)
	query, inQuery := m.node.(*ast.QueryDecl)
	cmd, inCommand := m.node.(*ast.CommandDecl)
	ast.Inspect(m.body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if !inEvent {
				return true
			}
			if id, ok := s.Target.(*ast.Ident); ok {
				if o := p.Info.Uses[id]; o != nil && o.Kind == sema.ObjField && o.Var != nil {
					// An event's parameter that a sensitive field takes is
					// kept in the event store and the calls' journal as it
					// is unless it is sensitive too (W1021).
					if p.sink(s.Value, id.Name, o.Var.Personal, p.subjectOf(o.Var), true) {
						p.flow(p.label(s.Value), FlowField, m.decl.Name, id.Name, s)
					}
				}
			}
		case *ast.ReturnStmt:
			if inQuery && s.Result != nil {
				if l := p.label(s.Result); len(l) > 0 {
					p.flow(l, FlowResult, m.decl.Name+"."+query.Name.Name, "", s)
				}
			}
		case *ast.CallExpr:
			if inQuery {
				p.resultFields(query, s)
			}
			p.call(s, inCommand, cmd)
		case *ast.ForgetStmt:
			if id, ok := types.Unwrap(p.Info.Types[s.X]).(*types.ID); ok {
				if !subjects[id.Owner] {
					p.Report(diag.W1020, rangeOf(s.X), id.Owner.Name)
				}
				p.out.Forgets = append(p.out.Forgets, Forget{In: m.decl, Member: m.node, Subject: id.Owner, Node: s})
			}
		}
		return true
	})
}

// sourceOf is the source of a personal field or parameter of self.
func (p *piiPass) sourceOf(v *types.Var) origin {
	var pers *ast.Personal
	switch n := v.Node.(type) {
	case *ast.FieldDecl:
		pers = n.Personal
	case *ast.Param:
		pers = n.Personal
	}
	s := origin{subject: p.subjectOf(v)}
	if pers != nil && pers.Subject != nil {
		s.path = pers.Subject.String()
	}
	return s
}

func (p *piiPass) subjectOf(v *types.Var) *types.Decl {
	switch v.Node.(type) {
	case *ast.FieldDecl:
		return p.fieldSubject(v)
	case *ast.Param:
		return p.paramSubject(v)
	}
	return nil
}

// call checks the call arguments that go into sinks.
func (p *piiPass) call(x *ast.CallExpr, inCommand bool, cmd *ast.CommandDecl) {
	c := p.Info.Calls[x]
	if c == nil {
		return
	}
	var params []*types.Var
	var kind FlowKind
	var target string
	if c.Decl != nil {
		target = c.Decl.Name
	}
	switch {
	case c.Kind == sema.CallMethod && c.Method.Kind == types.Event:
		params, kind, target = c.Method.Params, FlowEvent, target+"."+c.Method.Name
	case c.Kind == sema.CallRequest:
		params, kind, target = c.Method.Params, FlowRequest, target+"."+c.Method.Name
	case c.Kind == sema.CallUpsert:
		params, kind = c.Decl.Fields, FlowUpsert
	case c.Kind == sema.CallMethod && c.Method.Kind == types.Notification:
		// Notifications are not sinks: the flow is only recorded in the map.
		for _, a := range x.Args.Args {
			if l := p.label(a.Value); a.Name != nil && len(l) > 0 {
				p.flow(l, FlowNotification, target+"."+c.Method.Name, a.Name.Name, a.Value)
				p.site(x, a.Name.Name, a.Value, l)
			}
		}
		return
	case c.Kind == sema.CallMethod && c.Method.Kind == types.Error:
		// An error goes back to the caller as it is: in the answer, on the
		// screen, in the log; sensitive data never goes there (E0908).
		if x.Args == nil {
			return
		}
		for _, a := range x.Args.Args {
			if l := p.label(a.Value); a.Name != nil && len(l) > 0 {
				p.Report(diag.E0908, rangeOf(a.Value), target+"."+c.Method.Name, l.String(), a.Name.Name)
			}
		}
		return
	case c.Kind == sema.CallCommand, c.Kind == sema.CallMethod && c.Method.Kind == types.Command:
		for _, a := range x.Args.Args {
			if a.Name == nil {
				continue
			}
			prm := paramByName(c.Method.Params, a.Name.Name)
			l := p.label(a.Value)
			switch {
			case prm == nil || len(l) == 0:
			case !prm.Personal:
				p.Report(diag.E0903, rangeOf(a.Value), prm.Name, c.Decl.Name+"."+c.Method.Name)
			default:
				p.flow(l, FlowCommand, target+"."+c.Method.Name, prm.Name, a.Value)
			}
		}
		return
	default:
		return
	}
	for _, a := range x.Args.Args {
		if a.Name == nil {
			continue
		}
		prm := paramByName(params, a.Name.Name)
		if prm == nil {
			continue
		}
		sunk := p.sink(a.Value, prm.Name, prm.Personal, p.subjectOf(prm), inCommand)
		if sunk {
			p.flow(p.label(a.Value), kind, target, prm.Name, a.Value)
		}
		if kind == FlowRequest && prm.Personal {
			if l := p.valueLabel(a.Value); sunk || len(l) > 0 {
				p.site(x, prm.Name, a.Value, l.add(p.label(a.Value)))
			}
		}
		if kind == FlowRequest && !prm.Personal {
			p.freeTextOut(a.Value, target, prm.Name)
		}
	}
	if kind == FlowUpsert {
		p.upsertSubjects(x, c.Decl)
	}
}

func paramByName(params []*types.Var, name string) *types.Var {
	for _, v := range params {
		if v.Name == name {
			return v
		}
	}
	return nil
}

// sink checks the flow of a value into place name. It returns true if
// personal data goes into a personal place without errors.
func (p *piiPass) sink(value ast.Expr, name string, personal bool, subject *types.Decl, inCommand bool) bool {
	l := p.label(value)
	if !personal {
		if len(l) > 0 {
			p.Report(diag.E0901, rangeOf(value), l.String(), name)
		}
		return false
	}
	if len(l) == 0 {
		if inCommand {
			p.plainParam(value, name)
		}
		return false
	}
	if subject == nil {
		return true // an external request: the subject is not set
	}
	if ds := l.subjects(); len(ds) > 1 || !ds[subject] {
		p.Report(diag.E0902, rangeOf(value), name, subject.Name, l.String())
		return false
	}
	return true
}

// resultFields records the fields of a value a query builds that carry
// sensitive data (plan 0054): its answer's, for the egress guard.
func (p *piiPass) resultFields(query *ast.QueryDecl, x *ast.CallExpr) {
	c := p.Info.Calls[x]
	if c != nil && c.Method != nil && c.Method.Kind == types.Query && c.Method.Node != nil {
		p.calls[query] = append(p.calls[query], c.Method.Node)
		return
	}
	if c == nil || c.Kind != sema.CallConstruct || c.Decl == nil || x.Args == nil {
		return
	}
	for _, a := range x.Args.Args {
		if a.Name == nil {
			continue
		}
		f := c.Decl.Name + "." + a.Name.Name
		if len(p.label(a.Value)) > 0 {
			if !slices.Contains(p.sensitive[query], f) {
				p.sensitive[query] = append(p.sensitive[query], f)
			}
		}
		if p.readsFreeText(a.Value) {
			if !slices.Contains(p.freeText[query], f) {
				p.freeText[query] = append(p.freeText[query], f)
			}
		}
	}
}

// freeTextOut: free text a person typed (@freetext) goes to an external
// system's request into a parameter that is not sensitive (plan 0054, W1022).
func (p *piiPass) freeTextOut(value ast.Expr, target, name string) {
	ast.Inspect(value, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if o := p.Info.Uses[id]; o != nil && o.Var != nil && freeText(o.Var) {
				p.Report(diag.W1022, rangeOf(id), id.Name, target, name)
				return false
			}
		}
		return true
	})
}

// readsFreeText reports whether an expression reads a @freetext field or
// parameter.
func (p *piiPass) readsFreeText(x ast.Expr) bool {
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.Ident:
			if o := p.Info.Uses[e]; o != nil && o.Var != nil && freeText(o.Var) {
				found = true
			}
		case *ast.SelectorExpr:
			// A record's field: r.remark of a ride read in a query.
			if r, ok := types.Unwrap(p.Info.Types[e.X]).(*types.Record); ok {
				if f := r.Owner.Field(e.Sel.Name); f != nil && freeText(f) {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// freeText reports whether a field or a parameter is marked @freetext.
func freeText(v *types.Var) bool {
	switch n := v.Node.(type) {
	case *ast.FieldDecl:
		return n.FreeText != nil
	case *ast.Param:
		return n.FreeText != nil
	}
	return false
}

// plainParam: a non-personal command parameter in a personal place (W1021).
// A value's personal field is not one: the engine seals it wherever the
// value goes (profile.email of a parameter profile Profile).
func (p *piiPass) plainParam(value ast.Expr, name string) {
	ast.Inspect(value, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if v, ok := types.Unwrap(p.Info.Types[sel.X]).(*types.Value); ok {
				if f := v.Decl.Field(sel.Sel.Name); f != nil && f.Personal {
					return false
				}
			}
		}
		if id, ok := n.(*ast.Ident); ok {
			if o := p.Info.Uses[id]; o != nil && o.Kind == sema.ObjParam && o.Var != nil && !o.Var.Personal {
				p.Report(diag.W1021, rangeOf(id), id.Name, name)
				return false
			}
		}
		return true
	})
}

// label computes the label of an expression.
func (p *piiPass) label(x ast.Expr) label {
	var l label
	ast.Inspect(x, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.Ident:
			o := p.Info.Uses[e]
			if o == nil {
				return true
			}
			switch o.Kind {
			case sema.ObjField, sema.ObjParam:
				if o.Var != nil && o.Var.Personal {
					l = l.add(label{p.sourceOf(o.Var): true})
				}
			case sema.ObjLocal:
				l = l.add(p.locals[o.Node])
			}
		case *ast.SelectorExpr:
			switch r := types.Unwrap(p.Info.Types[e.X]).(type) {
			case *types.Record:
				f := r.Owner.Field(e.Sel.Name)
				if f == nil || !f.Personal {
					break
				}
				if p.isAfter(e.X) {
					// after.phone is the field of self after the events.
					l = l.add(label{p.sourceOf(f): true})
					return false
				}
				// A record field: c.phone in a query.
				o := origin{subject: p.fieldSubject(f), foreign: true, of: readable(e.X), path: "id"}
				if pers := f.Node.(*ast.FieldDecl).Personal; pers != nil && pers.Subject != nil {
					o.path = pers.Subject.String()
				}
				l = l.add(label{o: true})
			}
		case *ast.CallExpr:
			// Query results and method calls are not labeled: a label comes
			// only from the arguments of pure functions and constructors.
			// schedule returns a new Timer.Id: the command arguments do
			// not go into it.
			if c := p.Info.Calls[e]; c != nil && (c.Kind == sema.CallQuery || c.Kind == sema.CallCommand ||
				c.Kind == sema.CallBuiltin && c.Builtin == "schedule") {
				return false
			}
		}
		return true
	})
	for s := range l {
		if s.subject == nil {
			delete(l, s)
		}
	}
	return l
}

// valueLabel is the sensitive fields of values in x: who.email of a
// query's answer in prepare. Such a field names its subject by an id the
// value holds, @sensitive(member); only the subjects of an external
// request's arguments use it (RFC §20.2, rule 7).
func (p *piiPass) valueLabel(x ast.Expr) label {
	var l label
	ast.Inspect(x, func(n ast.Node) bool {
		e, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		v, ok := types.Unwrap(p.Info.Types[e.X]).(*types.Value)
		if !ok {
			return true
		}
		f := v.Decl.Field(e.Sel.Name)
		if f == nil || !f.Personal {
			return true
		}
		o := origin{subject: p.fieldSubject(f), foreign: true}
		if pers := f.Node.(*ast.FieldDecl).Personal; pers != nil && pers.Subject != nil {
			o.of, o.path = readable(e.X), pers.Subject.String()
		}
		l = l.add(label{o: true})
		return true
	})
	return l
}

// site records the subjects of argument arg (the expression value) of call
// x with label l: only in commands and reactions, where the call goes into
// a unit of work. A value from a record or a value the call cannot reach
// the subject of has nobody's key to be stored under (E0909).
func (p *piiPass) site(x *ast.CallExpr, arg string, value ast.Expr, l label) {
	switch p.cur.node.(type) {
	case *ast.CommandDecl, *ast.OnDecl:
	default:
		return
	}
	for s := range l {
		var path []string
		if s.path != "" {
			path = strings.Split(s.path, ".")
		}
		if s.foreign {
			if s.of == nil || !s.subject.Kind.HasID() {
				p.Report(diag.E0909, rangeOf(value), arg, s.subject.Name)
				continue
			}
			p.out.Sites[x] = append(p.out.Sites[x], SiteSubject{Arg: arg, Subject: s.subject, Path: path, Of: s.of})
			continue
		}
		p.out.Sites[x] = append(p.out.Sites[x], SiteSubject{Arg: arg, Subject: s.subject, Path: path})
	}
	ss := p.out.Sites[x]
	sort.Slice(ss, func(i, j int) bool {
		a, b := ss[i], ss[j]
		if a.Arg != b.Arg {
			return a.Arg < b.Arg
		}
		if a.Subject.Name != b.Subject.Name {
			return a.Subject.Name < b.Subject.Name
		}
		if (a.Of == nil) != (b.Of == nil) {
			return a.Of == nil
		}
		if a.Of != nil && a.Of.Pos() != b.Of.Pos() {
			return a.Of.Pos() < b.Of.Pos()
		}
		return strings.Join(a.Path, ".") < strings.Join(b.Path, ".")
	})
}

// isAfter: x is after, the state of self after the events.
func (p *piiPass) isAfter(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	if !ok {
		return false
	}
	o := p.Info.Uses[id]
	return o != nil && o.Kind == sema.ObjBuiltin && o.Name == "after"
}

// readable returns x when the call can read it again to find a subject: a
// name or its fields (who, link.info); nil for anything else, a query
// call for one.
func readable(x ast.Expr) ast.Expr {
	switch e := x.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		if !e.Safe && readable(e.X) != nil {
			return x
		}
	}
	return nil
}

// upsertSubjects: a projection operation sets a personal field but not the
// field of its subject (E0906).
func (p *piiPass) upsertSubjects(x *ast.CallExpr, d *types.Decl) {
	if x.Args == nil {
		return
	}
	passed := map[string]bool{}
	for _, a := range x.Args.Args {
		if a.Name != nil {
			passed[a.Name.Name] = true
		}
	}
	for _, a := range x.Args.Args {
		if a.Name == nil {
			continue
		}
		f := d.Field(a.Name.Name)
		if f == nil || !f.Personal {
			continue
		}
		fd, ok := f.Node.(*ast.FieldDecl)
		if !ok || fd.Personal == nil || fd.Personal.Subject == nil {
			continue
		}
		if root := fd.Personal.Subject.Elems[0].Name; root != "id" && !passed[root] {
			p.Report(diag.E0906, rangeOf(a.Value), a.Name.Name, d.Name, fd.Personal.Subject.String(), root)
		}
	}
}
