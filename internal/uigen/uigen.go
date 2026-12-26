// Package uigen builds the UI program model.UI from a checked model
// (RFC §22): apps, screens with numbered nodes, places,
// primitives and texts. Omitted parts that bind data are filled in here
// with fields with default primitives (RFC §22.9), so the platform runtime
// needs only the screen description. The input is a model without errors.
package uigen

import (
	"encoding/json"
	"math/big"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/constant"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// maxAutoDepth is the depth of nested fields the automatic UI builds: a
// value object may refer to itself through T?.
const maxAutoDepth = 4

// Generate builds the UI program.
func Generate(info *sema.Info) *model.UI {
	out := &model.UI{Apps: []model.UIApp{}, Screens: []model.UIScreen{}, Primitives: []model.UIPrimitive{}}
	u := info.UI
	if u == nil {
		return out
	}
	for _, p := range u.Primitives {
		out.Primitives = append(out.Primitives, primitive(p))
	}
	out.Types = []model.UIType{}
	for _, d := range info.DeclList {
		switch d.Kind {
		case types.EnumDecl:
			t := model.UIType{Name: d.Name, Context: d.Context}
			for _, v := range d.Values {
				t.Values = append(t.Values, v.Name)
			}
			out.Types = append(out.Types, t)
		case types.ValueDecl:
			t := model.UIType{Name: d.Name, Context: d.Context}
			for _, f := range d.Fields {
				t.Fields = append(t.Fields, model.UIParam{Name: f.Name, Type: f.Type.String()})
			}
			out.Types = append(out.Types, t)
		}
	}
	placeIDs := map[*sema.Place]int{} // node numbers of places on screens
	for _, s := range u.Screens {
		b := &builder{info: info, u: u, apps: s.Apps, ids: map[*sema.Node]int{}}
		us := model.UIScreen{Name: s.Name, Title: s.Title, Icon: s.Icon, Nodes: b.nodes(s.Nodes)}
		if s.Section != nil {
			us.Section, us.Order = s.Section.Real().Name, s.Order
		}
		for _, p := range s.Params {
			us.Params = append(us.Params, model.UIParam{Name: p.Name, Type: p.Type.String()})
		}
		out.Screens = append(out.Screens, us)
		for _, a := range s.Apps {
			for _, pl := range a.Places {
				if pl.Screen == s {
					placeIDs[pl] = b.ids[pl.Node]
				}
			}
		}
	}
	for _, a := range u.Apps {
		b := &builder{info: info, u: u, apps: []*sema.App{a}, ids: map[*sema.Node]int{}}
		ua := model.UIApp{Name: a.Name, Title: a.Title, Language: a.Language, Platforms: a.Platforms,
			Roles: a.Roles, Auto: a.Auto, Module: a.Module, Nodes: b.nodes(a.Nodes), Screens: []string{}}
		for _, x := range a.Actors {
			ua.Actors = append(ua.Actors, x.Name)
		}
		if a.Me != nil {
			ua.Me = a.Me.Name
		}
		for _, s := range a.Screens {
			ua.Screens = append(ua.Screens, s.Name)
		}
		for _, pl := range a.Places {
			id := b.ids[pl.Node]
			screen := ""
			if pl.Screen != nil {
				id, screen = placeIDs[pl], pl.Screen.Name
			}
			owner, m := pl.Method()
			up := model.UIPlace{Name: pl.Name, Screen: screen, Node: id, Type: owner.Name, Method: m.Name, Command: m.Kind == types.Command}
			if pl.Param != nil {
				up.Param = pl.Param.Param.Name
			}
			ua.Places = append(ua.Places, up)
		}
		out.Apps = append(out.Apps, ua)
	}
	out.Tours = tours(u, placeIDs)
	if len(u.Titles) > 0 {
		out.Titles = u.Titles
	}
	if len(u.Texts) > 0 {
		out.Texts = map[string]map[string]string{}
		for lang, m := range u.Texts {
			out.Texts[lang] = map[string]string{}
			for key, t := range m {
				out.Texts[lang][key] = t.Value
			}
		}
	}
	return out
}

type builder struct {
	info *sema.Info
	u    *sema.UI
	apps []*sema.App
	ids  map[*sema.Node]int
	next int
}

func (b *builder) nodes(list []*sema.Node) []model.UINode {
	var out []model.UINode
	for _, n := range list {
		out = append(out, b.node(n))
	}
	return out
}

func (b *builder) id(n *sema.Node) int {
	b.next++
	if n != nil {
		b.ids[n] = b.next
	}
	return b.next
}

var nodeKinds = map[sema.NodeKind]string{
	sema.NodePrimitive: model.UIPrimitiveNode, sema.NodePart: model.UIPartNode,
	sema.NodeScreen: model.UIScreenNode, sema.NodeField: model.UIFieldNode, sema.NodeOn: model.UIOnNode,
}

func (b *builder) node(n *sema.Node) model.UINode {
	out := model.UINode{ID: b.id(n), Kind: nodeKinds[n.Kind], Key: n.Key, Label: n.Label, Field: n.Field, Text: n.TextKey}
	if n.Prim != nil {
		out.Primitive = n.Prim.Name
		out.Types = typeNames(n.Subst)
		out.Params = b.params(n.Prim, n.Params)
	}
	if n.Part != nil {
		out.Part = n.Part.Name
		out.Rows = rowPart(n.Parent, n.Part)
	}
	if n.Prim != nil && n.Prim.Children != nil {
		out.Rows = rowPart(n, n.Prim.Children)
	}
	if n.Kind == sema.NodeField {
		out.FieldType = n.FieldType.String()
		out.Input = n.Role == sema.RoleInput
		if f, ok := n.AST.(*ast.FieldNode); ok && f.ReadOnly.IsValid() && out.Input {
			out.ReadOnly = true // an extension's readonly(field) (plan 0068)
		}
	}
	out.Hint = b.hint(n)
	if n.Method != nil {
		out.Bind = b.bind(n.Owner, n.Method, n.Args)
		if n.Target != nil {
			t := b.arg(n.Target)
			out.Bind.Target = &t
		}
	}
	if n.To != nil {
		out.To = &model.UITransition{Screen: n.To.Name, Args: b.args(n.ToArgs)}
	}
	if n.Event != nil {
		out.Event = n.Event.Name
	}
	if n.Section != nil {
		out.Frame = n.Frame
		sec := &model.UISection{Name: n.Section.Name, Title: n.Section.Title, Icon: n.Section.Icon, Members: []model.UIMember{}}
		for _, m := range n.Members {
			sec.Members = append(sec.Members, model.UIMember{Screen: m.Screen.Name, Title: m.Screen.Title, Icon: m.Screen.Icon, Args: b.args(m.Args)})
		}
		out.Section = sec
	}
	out.Back = n.Back
	out.If = b.expr(n.Cond)
	out.Children = b.nodes(n.Children)
	for _, name := range n.Auto {
		out.Children = append(out.Children, b.autoPart(n, name)...)
	}
	out.Children = append(out.Children, b.addedInputs(n, out.Children)...)
	return out
}

// addedInputs are the inputs of a command's parameters an extension added
// (in Command, plan 0068) that a form listing its inputs does not list:
// the form of the tenant gets them.
func (b *builder) addedInputs(n *sema.Node, children []model.UINode) []model.UINode {
	if n.Method == nil || n.Method.Kind != types.Command || b.info.Added == nil {
		return nil
	}
	listed := map[string]bool{}
	var walk func([]model.UINode)
	walk = func(list []model.UINode) {
		for _, c := range list {
			if c.Kind == model.UIFieldNode && c.Input {
				listed[c.Field] = true
			}
			walk(c.Children)
		}
	}
	walk(children)
	if len(listed) == 0 {
		return nil // the inputs are automatic: they have every parameter
	}
	var out []model.UINode
	what := n.Owner.Name + "." + n.Method.Name + "."
	for _, a := range n.Args {
		if a.Input && a.Param != nil && b.info.Added[a.Param.Node] && !listed[a.Name] {
			out = append(out, b.autoField(a.Name, what+a.Name, a.Type, sema.RoleInput, 1))
		}
	}
	return out
}

func (b *builder) bind(owner *types.Decl, m *types.Method, args []*sema.Arg) *model.UIBind {
	out := &model.UIBind{Type: owner.Name, Method: m.Name, Command: m.Kind == types.Command, Args: b.args(args)}
	if m.Kind == types.Query {
		out.Result = m.Result.String()
		// The parameter of the query's @sorts enumeration chooses its order.
		sorts := module.SortsEnum(owner.Name[strings.LastIndex(owner.Name, ".")+1:], m.Name)
		for i := range out.Args {
			if t := strings.TrimSuffix(out.Args[i].Type, "?"); out.Args[i].Input && (t == sorts || strings.HasSuffix(t, "."+sorts)) {
				out.Args[i].Sort = true
			}
		}
	}
	return out
}

var sourceNames = map[sema.SourceKind]string{
	sema.SrcExpr: model.UIFromExpr, sema.SrcParam: model.UIFromParam, sema.SrcMe: model.UIFromMe,
	sema.SrcNew: model.UIFromNew, sema.SrcData: model.UIFromData, sema.SrcRow: model.UIFromRow,
	sema.SrcForm: model.UIFromForm, sema.SrcEvent: model.UIFromEvent, sema.SrcProvided: model.UIFromProvided,
	sema.SrcPrimitive: model.UIFromPrimitive, sema.SrcInput: model.UIFromInput,
}

func (b *builder) args(list []*sema.Arg) []model.UIArg {
	var out []model.UIArg
	for _, a := range list {
		out = append(out, b.arg(a))
	}
	return out
}

func (b *builder) arg(a *sema.Arg) model.UIArg {
	out := model.UIArg{Name: a.Name, Type: a.Type.String(), From: sourceNames[a.Source], Input: a.Input, Default: a.Default}
	if a.Default && a.Param != nil {
		if v, ok := b.info.Defaults[a.Param]; ok {
			out.Value = constJSON(v, a.Type)
		}
		out.CallerZone = b.info.CallerZone[a.Param]
	}
	switch a.Source {
	case sema.SrcExpr:
		out.Expr = b.expr(a.Code)
	case sema.SrcParam, sema.SrcProvided:
		out.Field = a.Field
	case sema.SrcData, sema.SrcRow, sema.SrcForm, sema.SrcEvent:
		out.Node, out.Field = b.ids[a.From], a.Field
	}
	return out
}

func (b *builder) expr(e *sema.Expr) *model.UIExpr {
	if e == nil {
		return nil
	}
	if e.IsConst {
		return &model.UIExpr{Value: constJSON(e.Const, e.Type)}
	}
	return &model.UIExpr{Func: e.Func, Args: b.args(e.Uses)}
}

func (b *builder) params(p *sema.Primitive, vals map[string]*sema.PrimValue) []model.UIPrimValue {
	var out []model.UIPrimValue
	for _, pp := range p.Params {
		v := vals[pp.Name]
		pv := model.UIPrimValue{Name: pp.Name}
		switch {
		case v == nil:
			continue
		case pp.Kind == sema.ParamValue && v.Value != nil:
			pv.Value = b.expr(v.Value)
		case pp.Kind == sema.ParamValue:
			if pp.Default == nil {
				continue
			}
			pv.Value = &model.UIExpr{Value: constJSON(pp.Default, pp.Type)}
		case pp.Kind == sema.ParamQuery || pp.Kind == sema.ParamSearch:
			if v.Method == nil {
				continue
			}
			pv.Query = b.bind(v.Owner, v.Method, v.Args)
		case pp.Kind == sema.ParamCommand:
			if v.Method == nil {
				continue
			}
			pv.Command = b.bind(v.Owner, v.Method, v.Args)
			if v.Target != nil {
				t := b.arg(v.Target)
				pv.Command.Target = &t
			}
			for _, p := range pp.Provided {
				pv.Provided = append(pv.Provided, p.Name)
			}
		case pp.Kind == sema.ParamStream:
			if v.Method == nil {
				continue
			}
			pv.Stream = b.bind(v.Owner, v.Method, v.Args)
		case pp.Kind == sema.ParamField:
			pv.Field = v.Field
		case pp.Kind == sema.ParamScreen:
			if v.Screen != nil {
				pv.Screen = v.Screen.Name
			}
		}
		out = append(out, pv)
	}
	return out
}

// autoPart builds an omitted part: value fields, query filters or command
// inputs with default primitives (RFC §22.7, §22.9).
func (b *builder) autoPart(n *sema.Node, name string) []model.UINode {
	p := n.Prim
	pt := p.Children
	if name != "children" {
		pt = p.Part(name)
	}
	partID := 0
	if pt != p.Children {
		partID = b.id(nil) // the part number comes before its fields, as for written parts
	}
	var fields []model.UINode
	switch pt.Binds {
	case sema.PartType:
		role := sema.RoleShow
		if p.Binds == sema.BindInput {
			role = sema.RoleInput
		}
		fields = b.autoFields(n.PartType(pt), role, 1)
	case sema.PartParams, sema.PartInputs:
		what := n.Owner.Name + "." + n.Method.Name + "."
		for _, a := range n.Args {
			if a.Input {
				fields = append(fields, b.autoField(a.Name, what+a.Name, a.Type, sema.RoleInput, 1))
			}
		}
		if t := n.Target; t != nil && t.Input {
			fields = append(fields, b.autoField(t.Name, n.Owner.Name, t.Type, sema.RoleInput, 1))
		}
	}
	if pt == p.Children {
		return fields
	}
	return []model.UINode{{ID: partID, Kind: model.UIPartNode, Part: pt.Name, Key: pt.Name, Auto: true, Rows: rowPart(n, pt), Children: fields}}
}

func (b *builder) autoFields(t types.Type, role sema.Role, depth int) []model.UINode {
	v, ok := types.Unwrap(t).(*types.Value)
	if !ok || depth > maxAutoDepth {
		return nil
	}
	var out []model.UINode
	for _, f := range v.Decl.Fields {
		out = append(out, b.autoField(f.Name, v.Decl.Name+"."+f.Name, f.Type, role, depth))
	}
	return out
}

func (b *builder) autoField(name, text string, t types.Type, role sema.Role, depth int) model.UINode {
	out := model.UINode{ID: b.id(nil), Kind: model.UIFieldNode, Field: name, Key: name, Text: text, FieldType: t.String(),
		Input: role == sema.RoleInput, Auto: true}
	d := b.u.DefaultFor(b.apps, t, role)
	if d == nil {
		return out // the check reported error E0707
	}
	out.Primitive = d.Prim.Name
	out.Types = typeNames(d.Prim.Infer(t))
	out.Params = b.params(d.Prim, d.Params)
	if pt := d.Prim.Children; pt != nil && pt.Binds == sema.PartType {
		out.Children = b.autoFields(t, role, depth+1)
	}
	return out
}

// rowPart: part pt of node n binds a row of its page or list.
func rowPart(n *sema.Node, pt *sema.Part) bool {
	if n == nil || n.Method == nil || n.Method.Kind != types.Query || pt.Binds != sema.PartType {
		return false
	}
	var elem types.Type
	switch r := n.Method.Result.(type) {
	case *types.Page:
		elem = r.Elem
	case *types.List:
		elem = r.Elem
	default:
		return false
	}
	return n.PartType(pt).String() == elem.String()
}

func typeNames(m map[string]types.Type) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		out[k] = v.String()
	}
	return out
}

// constJSON writes a constant in canonical JSON (RFC §31.3).
func constJSON(v constant.Value, t types.Type) json.RawMessage {
	data, _ := json.Marshal(constValue(v, types.Unwrap(t)))
	return data
}

func constValue(v constant.Value, t types.Type) any {
	switch v := v.(type) {
	case constant.None:
		return nil
	case bool, string:
		return v
	case constant.Text:
		return string(v)
	case constant.Enum:
		return v.Name
	case *big.Rat:
		if bt, ok := t.(*types.Basic); ok && (bt.Kind == types.Decimal || bt.Kind == types.Bigint) {
			if v.IsInt() {
				return v.Num().String()
			}
			return v.FloatString(decimals(v))
		}
		if v.IsInt() {
			return json.Number(v.Num().String())
		}
		f, _ := v.Float64()
		return f
	case constant.List:
		var elem types.Type
		switch c := t.(type) {
		case *types.List:
			elem = c.Elem
		case *types.Set:
			elem = c.Elem
		}
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = constValue(x, elem)
		}
		return out
	case constant.Struct:
		out := map[string]any{}
		var decl *types.Decl
		if vt, ok := t.(*types.Value); ok {
			decl = vt.Decl
		}
		names := make([]string, 0, len(v.Fields))
		for k := range v.Fields {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			var ft types.Type
			if decl != nil && decl.Field(k) != nil {
				ft = decl.Field(k).Type
			}
			out[k] = constValue(v.Fields[k], types.Unwrap(ft))
		}
		return out
	}
	return nil
}

// decimals is the number of digits after the point enough for an exact form.
func decimals(r *big.Rat) int {
	for n := 0; n < 30; n++ {
		d := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
		if new(big.Int).Mod(new(big.Int).Mul(r.Num(), d), r.Denom()).Sign() == 0 {
			return n
		}
	}
	return 30
}

func primitive(p *sema.Primitive) model.UIPrimitive {
	out := model.UIPrimitive{Name: p.Name, Std: p.Std, Binds: bindNames[p.Binds]}
	if p.Decl != nil {
		out.Context = p.Decl.Context
	}
	if p.BindType != nil {
		out.BindType = p.BindType.String()
	}
	for _, v := range p.Vars {
		out.Vars = append(out.Vars, model.UITypeVar{Name: v.Name, Constraint: v.Constraint})
	}
	for _, pp := range p.Params {
		up := model.UIPrimParam{Name: pp.Name, Kind: paramKinds[pp.Kind], Optional: pp.Optional, Auto: pp.Auto}
		if pp.Type != nil {
			up.Type = pp.Type.String()
		}
		for _, v := range pp.Provided {
			up.Provided = append(up.Provided, model.UIParam{Name: v.Name, Type: v.Type.String()})
		}
		if pp.Record != nil {
			up.Record = pp.Record.String()
		}
		if pp.FieldType != nil {
			up.FieldType = pp.FieldType.String()
		}
		out.Params = append(out.Params, up)
	}
	if p.Children != nil {
		c := part(p.Children)
		out.Children = &c
	}
	for _, pt := range p.Parts {
		out.Parts = append(out.Parts, part(pt))
	}
	for _, e := range p.Events {
		ue := model.UIEvent{Name: e.Name}
		for _, v := range e.Params {
			ue.Params = append(ue.Params, model.UIParam{Name: v.Name, Type: v.Type.String()})
		}
		out.Events = append(out.Events, ue)
	}
	return out
}

func part(pt *sema.Part) model.UIPart {
	out := model.UIPart{Name: pt.Name, Binds: partNames[pt.Binds]}
	if pt.Type != nil {
		out.Type = pt.Type.String()
	}
	return out
}

var (
	bindNames = map[sema.BindKind]string{
		sema.BindNone: "", sema.BindQuery: "query", sema.BindCommand: "command",
		sema.BindScreen: "screen", sema.BindField: "field", sema.BindInput: "input", sema.BindSection: "section",
	}
	paramKinds = map[sema.ParamKind]string{
		sema.ParamValue: "value", sema.ParamQuery: "query", sema.ParamSearch: "search",
		sema.ParamField: "field", sema.ParamScreen: "screen", sema.ParamCommand: "command", sema.ParamStream: "stream",
	}
	partNames = map[sema.PartBinds]string{
		sema.PartNone: "", sema.PartType: "type", sema.PartParams: "params",
		sema.PartInputs: "inputs", sema.PartScreens: "screens",
	}
)

// hint is a node's @hint (compiler plan 0059): its line's, else, for a
// field, the field's declaration's — of the row or data type its label
// names (OrderRow.placedAt), else of the type its primitive is bound to.
func (b *builder) hint(n *sema.Node) string {
	switch x := n.AST.(type) {
	case *ast.PrimNode:
		if x.Hint != nil {
			return strings.Trim(x.Hint.Value, `"`)
		}
	case *ast.FieldNode:
		if x.Hint != nil {
			return strings.Trim(x.Hint.Value, `"`)
		}
	}
	if n.Kind != sema.NodeField || n.Field == "" {
		return ""
	}
	var owners []string
	if t, _, ok := strings.Cut(n.TextKey, "."+n.Field); ok && t != "" {
		owners = append(owners, t)
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Owner != nil {
			owners = append(owners, p.Owner.Name)
			break
		}
	}
	for _, name := range owners {
		for _, d := range b.info.DeclList {
			if d.Name != name && !strings.HasSuffix(d.Name, "."+name) {
				continue
			}
			for _, f := range d.Fields {
				if fd, ok := f.Node.(*ast.FieldDecl); ok && f.Name == n.Field && fd.Hint != nil {
					return strings.Trim(fd.Hint.Value, `"`)
				}
			}
		}
	}
	return ""
}

// tours are the model's tours with their steps' nodes numbered as the
// screens number them.
func tours(u *sema.UI, placeIDs map[*sema.Place]int) []model.UITour {
	var out []model.UITour
	for _, t := range u.Tours {
		ut := model.UITour{Name: t.Name, Title: t.Title, App: t.App.Name, Roles: t.Roles, First: t.First, Feature: t.Feature, Demo: t.Demo, Steps: []model.UITourStep{}}
		for _, s := range t.Steps {
			st := model.UITourStep{Screen: s.Screen.Name, Text: s.Text, Do: s.Do, Then: s.Then}
			if s.At != nil {
				st.Field = s.At.Field
				for _, pl := range t.App.Places {
					if pl.Node == s.At && pl.Param == nil {
						st.Place, st.Node = pl.Name, placeIDs[pl]
					}
				}
			}
			ut.Steps = append(ut.Steps, st)
		}
		out = append(out, ut)
	}
	return out
}
