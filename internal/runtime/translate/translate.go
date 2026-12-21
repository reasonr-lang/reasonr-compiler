// Package translate carries the values of one version of a model's schema
// into another's (RFC §32). Schema numbers — of types, methods, fields,
// enum values — change between versions; names do not, and a renamed
// member keeps its old name (was). An engine that keeps state in schema
// numbers and changes its program while running re-encodes that state
// with a Translator, and translates the calls made under the previous
// version.
package translate

import (
	"errors"
	"fmt"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/record"
)

// ErrGone: the value names a type, method or enum value the target schema
// does not have.
var ErrGone = errors.New("gone in the new schema")

// Translator carries values of schema From into schema To. It is safe for
// concurrent use.
type Translator struct {
	from, to *model.Schema
	rec      *record.Codec
	// Same: the schemas number everything alike, values pass as they are.
	same  bool
	types []model.TypeRef // by the From number - 1: the To number, 0 — gone
	// By the From type number - 1: the To number of each method, field and
	// index by its From number (absent — gone); the From field of each To
	// field (by the To field's position, -1 — new); the To position of each
	// enum value (-1 — gone).
	methods []map[model.MethodRef]model.MethodRef
	fields  []map[model.FieldRef]model.FieldRef
	sources [][]int
	indexes []map[model.IndexRef]model.IndexRef
	enums   [][]int
}

// New returns the translator from schema from to schema to.
func New(from, to *model.Schema) *Translator {
	t := &Translator{from: from, to: to, rec: record.New(to), types: make([]model.TypeRef, len(from.Types))}
	n := len(from.Types)
	t.methods, t.fields, t.sources = make([]map[model.MethodRef]model.MethodRef, n), make([]map[model.FieldRef]model.FieldRef, n), make([][]int, n)
	t.indexes, t.enums = make([]map[model.IndexRef]model.IndexRef, n), make([][]int, n)
	same := len(from.Types) == len(to.Types)
	for i := range from.Types {
		ft := &from.Types[i]
		tt := to.Lookup(ft.Name)
		if tt == nil || tt.Name != ft.Name {
			same = false
			continue
		}
		t.types[i] = tt.Ref
		same = same && tt.Ref == ft.Ref && len(tt.Methods) == len(ft.Methods) && len(tt.Fields) == len(ft.Fields) &&
			len(tt.Indexes) == len(ft.Indexes) && len(tt.Enum) == len(ft.Enum)
		t.methods[i] = make(map[model.MethodRef]model.MethodRef, len(ft.Methods))
		for j := range ft.Methods {
			fm := &ft.Methods[j]
			if tm := methodOf(tt, fm); tm != nil {
				t.methods[i][fm.Ref] = tm.Ref
				same = same && tm.Ref == fm.Ref && sameFields(fm.Params, tm.Params)
			} else {
				same = false
			}
		}
		t.fields[i] = make(map[model.FieldRef]model.FieldRef, len(ft.Fields))
		for j := range ft.Fields {
			if k := fieldOf(tt.Fields, &ft.Fields[j]); k >= 0 {
				t.fields[i][ft.Fields[j].Ref] = tt.Fields[k].Ref
			}
		}
		t.sources[i] = sourcesOf(ft.Fields, tt.Fields)
		same = same && sameFields(ft.Fields, tt.Fields)
		t.indexes[i] = make(map[model.IndexRef]model.IndexRef, len(ft.Indexes))
		for j := range ft.Indexes {
			if ti := tt.Index(ft.Indexes[j].Name); ti != nil {
				t.indexes[i][ft.Indexes[j].Ref] = ti.Ref
			}
		}
		t.enums[i] = make([]int, len(ft.Enum))
		for j, name := range ft.Enum {
			t.enums[i][j] = -1
			was := ""
			if j < len(ft.EnumWas) {
				was = ft.EnumWas[j]
			}
			for k, nn := range tt.Enum {
				if nn == name || k < len(tt.EnumWas) && tt.EnumWas[k] == name || was != "" && was == nn {
					t.enums[i][j] = k
				}
			}
			same = same && t.enums[i][j] == j
		}
	}
	t.same = same
	return t
}

// methodOf is the method of t named as m, or renamed from or to it (was).
func methodOf(t *model.TypeInfo, m *model.MethodInfo) *model.MethodInfo {
	if x := t.Method(m.Name); x != nil {
		return x
	}
	for i := range t.Methods {
		if t.Methods[i].Was == m.Name || m.Was != "" && m.Was == t.Methods[i].Name {
			return &t.Methods[i]
		}
	}
	return nil
}

// fieldOf is the position in fields of the field f by name, or of the one
// that was f; -1 — none.
func fieldOf(fields []model.FieldInfo, f *model.FieldInfo) int {
	for k := range fields {
		if fields[k].Name == f.Name {
			return k
		}
	}
	for k := range fields {
		if fields[k].WasName != "" && fields[k].WasName == f.Name || f.WasName != "" && f.WasName == fields[k].Name {
			return k
		}
	}
	return -1
}

// sourcesOf gives each field of to the position of its field in from, -1 —
// a new one.
func sourcesOf(from, to []model.FieldInfo) []int {
	out := make([]int, len(to))
	for k := range to {
		out[k] = -1
		for j := range from {
			if from[j].Name == to[k].Name {
				out[k] = j
				break
			}
		}
		if out[k] >= 0 {
			continue
		}
		for j := range from {
			if to[k].WasName != "" && to[k].WasName == from[j].Name || from[j].WasName != "" && from[j].WasName == to[k].Name {
				out[k] = j
				break
			}
		}
	}
	return out
}

func sameFields(a, b []model.FieldInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Ref != b[i].Ref || a[i].Type.Kind != b[i].Type.Kind {
			return false
		}
	}
	return true
}

// From is the source schema; To the target.
func (t *Translator) From() *model.Schema { return t.from }

// To is the target schema.
func (t *Translator) To() *model.Schema { return t.to }

// Same reports whether the two schemas number everything alike: values
// pass as they are.
func (t *Translator) Same() bool { return t.same }

// Type is the target's number of the source type ref; false — gone. 0
// (built-in) stays 0.
func (t *Translator) Type(ref model.TypeRef) (model.TypeRef, bool) {
	if ref == 0 || t.same {
		return ref, true
	}
	if int(ref) > len(t.types) || t.types[ref-1] == 0 {
		return 0, false
	}
	return t.types[ref-1], true
}

// Method is the target's number of method m of source type owner.
func (t *Translator) Method(owner model.TypeRef, m model.MethodRef) (model.MethodRef, bool) {
	if t.same {
		return m, true
	}
	if owner == 0 || int(owner) > len(t.methods) {
		return 0, false
	}
	r, ok := t.methods[owner-1][m]
	return r, ok
}

// Field is the target's number of field f of source type owner.
func (t *Translator) Field(owner model.TypeRef, f model.FieldRef) (model.FieldRef, bool) {
	if t.same {
		return f, true
	}
	if owner == 0 || int(owner) > len(t.fields) {
		return 0, false
	}
	r, ok := t.fields[owner-1][f]
	return r, ok
}

// Path is the target's path of a source field path from type owner, into
// value objects.
func (t *Translator) Path(owner model.TypeRef, p model.FieldPath) (model.FieldPath, bool) {
	if t.same {
		return p, true
	}
	out := make(model.FieldPath, len(p))
	cur := owner
	for i, f := range p {
		r, ok := t.Field(cur, f)
		if !ok {
			return nil, false
		}
		out[i] = r
		if fi := fieldInfo(t.from.Type(cur), f); fi != nil {
			cur = fi.Type.Ref
		}
	}
	return out, true
}

func fieldInfo(ti *model.TypeInfo, f model.FieldRef) *model.FieldInfo {
	if ti == nil {
		return nil
	}
	for i := range ti.Fields {
		if ti.Fields[i].Ref == f {
			return &ti.Fields[i]
		}
	}
	return nil
}

// Index is the target's number of index ix of source type owner.
func (t *Translator) Index(owner model.TypeRef, ix model.IndexRef) (model.IndexRef, bool) {
	if t.same {
		return ix, true
	}
	if owner == 0 || int(owner) > len(t.indexes) {
		return 0, false
	}
	r, ok := t.indexes[owner-1][ix]
	return r, ok
}

// MethodInfo returns the source and target declarations of method m of
// source type owner; nil when either is missing.
func (t *Translator) MethodInfo(owner model.TypeRef, m model.MethodRef) (from, to *model.MethodInfo) {
	from = methodByRef(t.from.Type(owner), m)
	nt, ok := t.Type(owner)
	if !ok {
		return from, nil
	}
	nm, ok := t.Method(owner, m)
	if !ok {
		return from, nil
	}
	return from, methodByRef(t.to.Type(nt), nm)
}

func methodByRef(ti *model.TypeInfo, m model.MethodRef) *model.MethodInfo {
	if ti == nil {
		return nil
	}
	for i := range ti.Methods {
		if ti.Methods[i].Ref == m {
			return &ti.Methods[i]
		}
	}
	return nil
}

// Value carries v (from arena src) into arena dst: records by their
// fields' names, a new field with its default value; enum values by name;
// the numbers of identifiers' types. A value naming what the target does
// not have is ErrGone.
func (t *Translator) Value(dst, src *model.Arena, v model.Value) (model.Value, error) {
	if t.same {
		return dst.Copy(src, v), nil
	}
	return t.value(dst, src, v, 0)
}

const maxDepth = 64

func (t *Translator) value(dst, src *model.Arena, v model.Value, depth int) (model.Value, error) {
	if depth > maxDepth {
		return model.None, errors.New("translate: a value nested too deep")
	}
	switch v.Kind {
	case model.KindEnum:
		nt, ok := t.Type(v.Type)
		if !ok || v.Type == 0 || int(v.Type) > len(t.enums) || int(v.Lo) >= len(t.enums[v.Type-1]) || t.enums[v.Type-1][v.Lo] < 0 {
			return model.None, fmt.Errorf("enum value %d of %s: %w", v.Lo, t.typeName(v.Type), ErrGone)
		}
		return model.Value{Kind: model.KindEnum, Type: nt, Lo: uint64(t.enums[v.Type-1][v.Lo])}, nil
	case model.KindID:
		nt, ok := t.Type(v.Type)
		if !ok {
			return model.None, fmt.Errorf("identifier of %s: %w", t.typeName(v.Type), ErrGone)
		}
		if !v.Boxed() {
			v.Type = nt
			return v, nil
		}
		inner, err := t.value(dst, src, src.Elems(v)[0], depth+1)
		if err != nil {
			return model.None, err
		}
		return dst.ID(nt, inner), nil
	case model.KindRecord:
		if v.Type != 0 {
			return t.record(dst, src, v, depth)
		}
		return t.elems(dst, src, v, v.Type, depth)
	case model.KindList, model.KindSet, model.KindMap, model.KindPage, model.KindPageRequest:
		nt, ok := t.Type(v.Type)
		if !ok {
			return model.None, fmt.Errorf("a collection of %s: %w", t.typeName(v.Type), ErrGone)
		}
		return t.elems(dst, src, v, nt, depth)
	}
	return dst.Copy(src, v), nil
}

// elems carries a composite value element by element.
func (t *Translator) elems(dst, src *model.Arena, v model.Value, nt model.TypeRef, depth int) (model.Value, error) {
	m := dst.Mark()
	for _, e := range src.Elems(v) {
		x, err := t.value(dst, src, e, depth+1)
		if err != nil {
			dst.Drop(m)
			return model.None, err
		}
		dst.Push(x)
	}
	return dst.End(v.Kind, nt, m), nil
}

// record carries a record of a schema type by its fields' names.
func (t *Translator) record(dst, src *model.Arena, v model.Value, depth int) (model.Value, error) {
	nt, ok := t.Type(v.Type)
	if !ok {
		return model.None, fmt.Errorf("a record of %s: %w", t.typeName(v.Type), ErrGone)
	}
	tt := t.to.Type(nt)
	return t.fieldsInto(dst, src, src.Elems(v), t.sources[v.Type-1], tt.Fields, nt, depth)
}

// fieldsInto builds a record of type nt with fields to from the source
// values vals: sources gives each target field its source position.
func (t *Translator) fieldsInto(dst, src *model.Arena, vals []model.Value, sources []int, to []model.FieldInfo, nt model.TypeRef, depth int) (model.Value, error) {
	m := dst.Mark()
	for k := range to {
		var x model.Value
		var err error
		if j := sources[k]; j >= 0 && j < len(vals) {
			x, err = t.value(dst, src, vals[j], depth+1)
		} else {
			x, err = t.rec.FieldDefault(dst, &to[k])
		}
		if err != nil {
			dst.Drop(m)
			return model.None, fmt.Errorf("field %s: %w", to[k].Name, err)
		}
		dst.Push(x)
	}
	return dst.End(model.KindRecord, nt, m), nil
}

// Args carries the arguments args of a method with parameters from into
// one with parameters to, by the parameters' names.
func (t *Translator) Args(dst, src *model.Arena, from, to []model.FieldInfo, args model.Record) (model.Record, error) {
	if t.same {
		return dst.Copy(src, args.Value()).Record(), nil
	}
	nt, _ := t.Type(args.Type)
	v, err := t.fieldsInto(dst, src, src.Fields(args), sourcesOf(from, to), to, nt, 0)
	return v.Record(), err
}

// MethodArgs carries the arguments of method m of source type owner.
func (t *Translator) MethodArgs(dst, src *model.Arena, owner model.TypeRef, m model.MethodRef, args model.Record) (model.Record, error) {
	if t.same {
		return dst.Copy(src, args.Value()).Record(), nil
	}
	fm, tm := t.MethodInfo(owner, m)
	if fm == nil || tm == nil {
		return model.Record{}, fmt.Errorf("method %d of %s: %w", m, t.typeName(owner), ErrGone)
	}
	return t.Args(dst, src, fm.Params, tm.Params, args)
}

// Arg is the target's position of argument i (from 0) of method m of
// source type owner; -1 — gone.
func (t *Translator) Arg(owner model.TypeRef, m model.MethodRef, i int) int {
	if t.same {
		return i
	}
	fm, tm := t.MethodInfo(owner, m)
	if fm == nil || tm == nil || i < 0 || i >= len(fm.Params) {
		return -1
	}
	for k, s := range sourcesOf(fm.Params, tm.Params) {
		if s == i {
			return k
		}
	}
	return -1
}

// Subjects carries the personal-data subjects of the arguments of method m
// of source type owner; a subject of a gone argument is dropped.
func (t *Translator) Subjects(dst, src *model.Arena, owner model.TypeRef, m model.MethodRef, ss []model.ArgSubject) ([]model.ArgSubject, error) {
	if len(ss) == 0 {
		return nil, nil
	}
	out := make([]model.ArgSubject, 0, len(ss))
	for _, s := range ss {
		arg := t.Arg(owner, m, s.Arg)
		if arg < 0 && s.Arg >= 0 {
			continue
		}
		st, ok := t.Type(s.Subject.Type)
		if !ok {
			continue
		}
		id, err := t.Value(dst, src, s.Subject.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, model.ArgSubject{Arg: arg, Subject: model.Subject{Type: st, ID: id}})
	}
	return out, nil
}

func (t *Translator) typeName(ref model.TypeRef) string {
	if ti := t.from.Type(ref); ti != nil {
		return ti.Name
	}
	return fmt.Sprintf("type %d", ref)
}

// Caller carries a caller: its actor type and identifier, and its feature
// flags by name.
func (t *Translator) Caller(dst, src *model.Arena, c model.Caller) (model.Caller, error) {
	if t.same {
		c.Subject = dst.Copy(src, c.Subject)
		return c, nil
	}
	out := c
	var ok bool
	if out.Actor, ok = t.Type(c.Actor); !ok {
		return c, fmt.Errorf("the caller's actor %s: %w", t.typeName(c.Actor), ErrGone)
	}
	subject, err := t.Value(dst, src, c.Subject)
	if err != nil {
		return c, err
	}
	out.Subject = subject
	out.Features = model.Features{}
	for i := range t.from.Features {
		if !c.Features.Has(i) {
			continue
		}
		for j := range t.to.Features {
			if t.to.Features[j].Name == t.from.Features[i].Name {
				out.Features.Set(j)
			}
		}
	}
	return out, nil
}

// CommandCall carries a command call into arena dst.
func (t *Translator) CommandCall(dst *model.Arena, c model.CommandCall) (model.CommandCall, error) {
	out := c
	out.Arena = dst
	var ok bool
	if out.Entity, ok = t.Type(c.Entity); !ok {
		return out, fmt.Errorf("the command's %s: %w", t.typeName(c.Entity), ErrGone)
	}
	if out.Command, ok = t.Method(c.Entity, c.Command); !ok {
		return out, fmt.Errorf("command %d of %s: %w", c.Command, t.typeName(c.Entity), ErrGone)
	}
	var err error
	if out.ID, err = t.Value(dst, c.Arena, c.ID); err != nil {
		return out, err
	}
	if out.Args, err = t.MethodArgs(dst, c.Arena, c.Entity, c.Command, c.Args); err != nil {
		return out, err
	}
	out.Caller, err = t.Caller(dst, c.Arena, c.Caller)
	return out, err
}

// QueryCall carries a query call into arena dst.
func (t *Translator) QueryCall(dst *model.Arena, c model.QueryCall) (model.QueryCall, error) {
	out := c
	out.Arena = dst
	var ok bool
	if out.Type, ok = t.Type(c.Type); !ok {
		return out, fmt.Errorf("the query's %s: %w", t.typeName(c.Type), ErrGone)
	}
	if out.Query, ok = t.Method(c.Type, c.Query); !ok {
		return out, fmt.Errorf("query %d of %s: %w", c.Query, t.typeName(c.Type), ErrGone)
	}
	var err error
	if out.Args, err = t.MethodArgs(dst, c.Arena, c.Type, c.Query, c.Args); err != nil {
		return out, err
	}
	out.Caller, err = t.Caller(dst, c.Arena, c.Caller)
	return out, err
}

// Errors carries business errors: an error of a type by its name; a
// built-in one (Owner 0) as it is.
func (t *Translator) Errors(dst, src *model.Arena, es []model.BusinessError) ([]model.BusinessError, error) {
	if len(es) == 0 {
		return es, nil
	}
	out := make([]model.BusinessError, 0, len(es))
	for _, e := range es {
		x := model.BusinessError{Name: e.Name}
		if e.Owner == 0 {
			x.Args = dst.Copy(src, e.Args.Value()).Record()
			out = append(out, x)
			continue
		}
		var ok bool
		if x.Owner, ok = t.Type(e.Owner); !ok {
			return nil, fmt.Errorf("error %s of %s: %w", e.Name, t.typeName(e.Owner), ErrGone)
		}
		fm, tm := t.from.Type(e.Owner).Method(e.Name), t.to.Type(x.Owner).Method(e.Name)
		if fm == nil || tm == nil {
			return nil, fmt.Errorf("error %s of %s: %w", e.Name, t.typeName(e.Owner), ErrGone)
		}
		args, err := t.Args(dst, src, fm.Params, tm.Params, e.Args)
		if err != nil {
			return nil, err
		}
		x.Args = args
		if x.Subjects, err = t.Subjects(dst, src, e.Owner, fm.Ref, e.Subjects); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// Notifications carries notifications.
func (t *Translator) Notifications(dst, src *model.Arena, ns []model.Notification) ([]model.Notification, error) {
	if len(ns) == 0 {
		return ns, nil
	}
	out := make([]model.Notification, 0, len(ns))
	for _, n := range ns {
		if n.Owner == 0 { // a built-in one (a unit's change): no schema numbers
			n.Args = dst.Copy(src, n.Args.Value()).Record()
			n.To = dst.Copy(src, n.To)
			out = append(out, n)
			continue
		}
		var x model.Notification
		var ok bool
		if x.Owner, ok = t.Type(n.Owner); !ok {
			return nil, fmt.Errorf("a notification of %s: %w", t.typeName(n.Owner), ErrGone)
		}
		if x.Name, ok = t.Method(n.Owner, n.Name); !ok {
			return nil, fmt.Errorf("notification %d of %s: %w", n.Name, t.typeName(n.Owner), ErrGone)
		}
		var err error
		if x.Args, err = t.MethodArgs(dst, src, n.Owner, n.Name, n.Args); err != nil {
			return nil, err
		}
		if x.To, err = t.Value(dst, src, n.To); err != nil {
			return nil, err
		}
		if x.Subjects, err = t.Subjects(dst, src, n.Owner, n.Name, n.Subjects); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}
