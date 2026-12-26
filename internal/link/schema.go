package link

import (
	"slices"
	"sort"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// Schema merges the extension's schema ext, made from the base's
// declarations and the extension's code, with the base's schema base: the
// base's types and methods its bodies made (a fan-out's commands, a
// prepare's queries, an ACL's holders) and what the base's schema learned
// from its bodies (the reads of a query, the scopes, a prepare, the
// machines) come from base; the rest is ext's. Types and methods are
// numbered again as the compiler numbers them: by kind, then by name.
func Schema(base, ext *model.Schema) *model.Schema {
	out := *ext
	baseType := map[string]*model.TypeInfo{}
	for i := range base.Types {
		baseType[base.Types[i].Name] = &base.Types[i]
	}
	extType := map[string]bool{}
	type origin struct {
		fromBase bool
		ref      model.TypeRef // the type's number in its schema
	}
	var types []model.TypeInfo
	var origins []origin
	fromBase := map[string]map[string]bool{} // a type's methods taken from the base
	for _, t := range ext.Types {
		extType[t.Name] = true
		nt := cloneType(t)
		if bt := baseType[t.Name]; bt != nil {
			fromBase[t.Name] = fromBody(&nt, bt)
		}
		types = append(types, nt)
		origins = append(origins, origin{ref: t.Ref})
	}
	for _, t := range base.Types {
		if !extType[t.Name] {
			types = append(types, cloneType(t))
			origins = append(origins, origin{fromBase: true, ref: t.Ref})
		}
	}
	order := make([]int, len(types))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := types[order[a]], types[order[b]]
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.Name < y.Name
	})
	extRef := map[model.TypeRef]model.TypeRef{}
	baseRef := map[model.TypeRef]model.TypeRef{}
	byName := map[string]model.TypeRef{}
	for at, i := range order {
		ref := model.TypeRef(at + 1)
		byName[types[i].Name] = ref
		if origins[i].fromBase {
			baseRef[origins[i].ref] = ref
		} else {
			extRef[origins[i].ref] = ref
		}
	}
	// A base's ref of a type ext has maps through its name.
	for _, t := range base.Types {
		if _, ok := baseRef[t.Ref]; !ok {
			baseRef[t.Ref] = byName[t.Name]
		}
	}
	out.Types = make([]model.TypeInfo, len(types))
	for at, i := range order {
		t := types[i]
		m := extRef
		if origins[i].fromBase {
			m = baseRef
		}
		remapType(&t, m, baseRef, fromBase[t.Name])
		t.Ref = model.TypeRef(at + 1)
		out.Types[at] = t
	}
	// The scopes are the base's (their bodies made them) and the
	// extension's.
	out.Scopes = nil
	for _, s := range base.Scopes {
		bt := base.Type(s.Type)
		s.Type, s.Actor = baseRef[s.Type], baseRef[s.Actor]
		s.Query = methodRef(&out, s.Type, s.Query, bt)
		conds := slices.Clone(s.Conds)
		for i := range conds {
			conds[i].Field = fieldPath(&out, s.Type, conds[i].Field, bt)
		}
		s.Conds = conds
		out.Scopes = append(out.Scopes, s)
	}
	for _, s := range ext.Scopes {
		if !slices.ContainsFunc(out.Scopes, func(x model.ScopeInfo) bool { return x.Name == s.Name }) {
			s.Type, s.Actor = extRef[s.Type], extRef[s.Actor]
			out.Scopes = append(out.Scopes, s)
		}
	}
	for i := range out.Rollups {
		out.Rollups[i].Type = extRef[out.Rollups[i].Type]
	}
	if len(out.Migrations) == 0 {
		out.Migrations = base.Migrations
	}
	return &out
}

// fromBody takes into t what the base's schema learned from bodies the
// extension's program does not have, and the methods only the base has:
// it returns their names.
func fromBody(t *model.TypeInfo, bt *model.TypeInfo) map[string]bool {
	taken := map[string]bool{}
	t.Virtual = t.Virtual || bt.Virtual
	if len(bt.Machines) > len(t.Machines) {
		t.Machines = bt.Machines
	}
	if t.Grants == "" {
		t.Grants = bt.Grants
	}
	have := map[string]int{}
	for i, m := range t.Methods {
		have[m.Name] = i
	}
	for _, bm := range bt.Methods {
		i, ok := have[bm.Name]
		if !ok {
			// A method the base's bodies made: base refs, renumbered below.
			t.Methods = append(t.Methods, bm)
			taken[bm.Name] = true
			continue
		}
		m := &t.Methods[i]
		m.Reads = union(m.Reads, bm.Reads)
		m.Destructive = m.Destructive || bm.Destructive
		m.SensitiveResult = union(m.SensitiveResult, bm.SensitiveResult)
		m.FreeTextResult = union(m.FreeTextResult, bm.FreeTextResult)
		if bm.Prepare != "" && m.Prepare == "" {
			m.Prepare, m.Params = bm.Prepare, bm.Params
		}
		if bm.Blind {
			m.Blind, m.Increments = true, bm.Increments
		}
		if len(m.ACL) == 0 {
			m.ACL = bm.ACL
		}
	}
	// By kind, then by name, the correction last, as the compiler orders them.
	sort.SliceStable(t.Methods, func(a, b int) bool {
		x, y := t.Methods[a], t.Methods[b]
		if (x.Name == model.CorrectedEvent) != (y.Name == model.CorrectedEvent) {
			return y.Name == model.CorrectedEvent
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.Name < y.Name
	})
	for i := range t.Methods {
		t.Methods[i].Ref = model.MethodRef(i)
	}
	return taken
}

func union(a, b []string) []string {
	for _, x := range b {
		if !slices.Contains(a, x) {
			a = append(a, x)
		}
	}
	return a
}

// remapType renumbers the type references of t: m maps its schema's
// numbers; methods only the base had (Generated, from fromBody) map by
// baseRef.
func remapType(t *model.TypeInfo, m, baseRef map[model.TypeRef]model.TypeRef, fromBase map[string]bool) {
	ref := func(r model.TypeRef) model.TypeRef {
		if r == 0 {
			return 0
		}
		return m[r]
	}
	t.IDType = ref(t.IDType)
	t.Owner = ref(t.Owner)
	for i := range t.Callers {
		t.Callers[i] = ref(t.Callers[i])
	}
	for i := range t.CallersBy {
		t.CallersBy[i].Caller = ref(t.CallersBy[i].Caller)
	}
	for i := range t.Fields {
		remapField(&t.Fields[i], ref)
	}
	for i := range t.Methods {
		mi := &t.Methods[i]
		r := ref
		if fromBase[mi.Name] {
			r = func(x model.TypeRef) model.TypeRef {
				if x == 0 {
					return 0
				}
				return baseRef[x]
			}
		}
		for j := range mi.Access {
			mi.Access[j].Actor = r(mi.Access[j].Actor)
		}
		for j := range mi.Params {
			remapField(&mi.Params[j], r)
		}
		if mi.Result != nil {
			rt := remapT(*mi.Result, r)
			mi.Result = &rt
		}
		mi.Inner = r(mi.Inner)
	}
}

func remapField(f *model.FieldInfo, ref func(model.TypeRef) model.TypeRef) {
	f.Type = remapT(f.Type, ref)
	f.Inner = ref(f.Inner)
	if f.Personal != nil {
		p := *f.Personal
		p.SubjectType = ref(p.SubjectType)
		f.Personal = &p
	}
}

func remapT(t model.Type, ref func(model.TypeRef) model.TypeRef) model.Type {
	t.Ref = ref(t.Ref)
	if t.Elem != nil {
		e := remapT(*t.Elem, ref)
		t.Elem = &e
	}
	if t.Key != nil {
		k := remapT(*t.Key, ref)
		t.Key = &k
	}
	return t
}

// fieldPath is a base's field path of type bt in out's type t: by the
// fields' names.
func fieldPath(out *model.Schema, t model.TypeRef, path model.FieldPath, bt *model.TypeInfo) model.FieldPath {
	ti := out.Type(t)
	if ti == nil || bt == nil || len(path) == 0 || int(path[0]) >= len(bt.Fields) {
		return path
	}
	cp := slices.Clone(path)
	for i, f := range ti.Fields {
		if f.Name == bt.Fields[path[0]].Name {
			cp[0] = model.FieldRef(i)
		}
	}
	return cp
}

// methodRef is the number of the base's method q of the type now numbered
// t in out: by its name.
func methodRef(out *model.Schema, t model.TypeRef, q model.MethodRef, bt *model.TypeInfo) model.MethodRef {
	if bt == nil || int(q) >= len(bt.Methods) {
		return q
	}
	name := bt.Methods[q].Name
	if ti := out.Type(t); ti != nil {
		if m := ti.Method(name); m != nil {
			return m.Ref
		}
	}
	return q
}

// cloneType copies a type's slices so the merge changes no input.
func cloneType(t model.TypeInfo) model.TypeInfo {
	t.Fields = slices.Clone(t.Fields)
	t.Indexes = slices.Clone(t.Indexes)
	t.Callers = slices.Clone(t.Callers)
	t.CallersBy = slices.Clone(t.CallersBy)
	t.Methods = slices.Clone(t.Methods)
	for i := range t.Methods {
		t.Methods[i].Access = slices.Clone(t.Methods[i].Access)
		t.Methods[i].Params = slices.Clone(t.Methods[i].Params)
	}
	return t
}
