package vm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// The differential runner (compiler plan 0055, G1): with Differential
// execution every call from outside runs first on the interpreter, then on
// the compiled code, and their results — the unit of work, the errors, the
// query's result, the failure — must be equal. The environment is read
// twice (nothing commits in between), but what it gives once is taped: the
// identifiers it issues and the external systems' answers are the
// interpreter's on the compiled run too.

// ErrDiverged is the compiled code's result differing from the
// interpreter's.
var ErrDiverged = errors.New("the compiled code diverged from the interpreter")

type differentialKey struct{}

// differentialRun is what a run of a differential call takes from its
// context: the compiled code to run (nil — the interpreter) and the tape.
type differentialRun struct {
	cf   []compiledFunc
	tape *tape
}

// tape holds what the interpreter's run got from the environment once, for
// the compiled run to get the same.
type tape struct {
	a        *model.Arena
	replay   bool
	ids      []taped
	answers  []taped
	nid, nan int
	diverged string
}

type taped struct {
	t   model.TypeRef
	v   model.Value
	err error
}

func (t *tape) diverge(format string, args ...any) error {
	if t.diverged == "" {
		t.diverged = fmt.Sprintf(format, args...)
	}
	return fmt.Errorf("%w: %s", ErrDiverged, t.diverged)
}

// tapeEnv is the environment of a differential call's run.
type tapeEnv struct {
	model.Env
	t *tape
}

func (e tapeEnv) NewID(ctx context.Context, a *model.Arena, ty model.TypeRef) (model.Value, error) {
	t := e.t
	if t.replay {
		if t.nid >= len(t.ids) || t.ids[t.nid].t != ty {
			return model.None, t.diverge("identifier %d of type %d not issued to the interpreter", t.nid, ty)
		}
		x := t.ids[t.nid]
		t.nid++
		return a.Copy(t.a, x.v), x.err
	}
	v, err := e.Env.NewID(ctx, a, ty)
	t.ids = append(t.ids, taped{t: ty, v: t.a.Copy(a, v), err: err})
	return v, err
}

// externalQuery asks an external system through the env, or the tape.
func (r *run) externalQuery(ee model.ExternalEnv, system model.TypeRef, query model.MethodRef, args model.Record) (model.Value, error) {
	t := r.tape
	if t == nil {
		return ee.ExternalQuery(r.ctx, r.a, system, query, args)
	}
	if t.replay {
		if t.nan >= len(t.answers) || t.answers[t.nan].t != system {
			return model.None, t.diverge("external query %d to system %d not asked by the interpreter", t.nan, system)
		}
		x := t.answers[t.nan]
		t.nan++
		return r.a.Copy(t.a, x.v), x.err
	}
	v, err := ee.ExternalQuery(r.ctx, r.a, system, query, args)
	t.answers = append(t.answers, taped{t: system, v: t.a.Copy(r.a, v), err: err})
	return v, err
}

// both runs call on the interpreter, then on the compiled code, and
// compares their results: res gives a result's arena and value to compare,
// free lets go of the compiled run's result.
func both[T any](m *Machine, ctx context.Context, call func(context.Context) (T, error),
	res func(T) (*model.Arena, any), free func(T)) (T, error) {
	t := &tape{a: model.NewArena()}
	x, xerr := call(context.WithValue(ctx, differentialKey{}, &differentialRun{tape: t}))
	t.replay = true
	y, yerr := call(context.WithValue(ctx, differentialKey{}, &differentialRun{cf: m.compiled, tape: t}))
	d := t.diverged
	if d == "" && (t.nid != len(t.ids) || t.nan != len(t.answers)) {
		d = fmt.Sprintf("the compiled code took %d of %d identifiers, %d of %d answers", t.nid, len(t.ids), t.nan, len(t.answers))
	}
	if d == "" {
		d = differentErrors(xerr, yerr)
	}
	if d == "" && xerr == nil {
		ax, vx := res(x)
		ay, vy := res(y)
		d = different("", ax, reflect.ValueOf(vx), ay, reflect.ValueOf(vy))
	}
	if yerr == nil {
		free(y)
	}
	if d != "" {
		if xerr == nil {
			free(x)
		}
		var zero T
		return zero, &Fault{Err: fmt.Errorf("%w: %s", ErrDiverged, d)}
	}
	return x, xerr
}

func differentErrors(x, y error) string {
	switch {
	case x == nil && y == nil:
		return ""
	case x == nil || y == nil:
		return fmt.Sprintf("failure: interpreter %v, compiled %v", x, y)
	case errors.Is(x, ErrInternal) && errors.Is(y, ErrInternal):
		return "" // their stacks differ
	case x.Error() != y.Error():
		return fmt.Sprintf("failure: interpreter %v, compiled %v", x, y)
	}
	return ""
}

var (
	valueType  = reflect.TypeFor[model.Value]()
	recordType = reflect.TypeFor[model.Record]()
	arenaType  = reflect.TypeFor[*model.Arena]()
	timeType   = reflect.TypeFor[time.Time]()
)

// different describes the first difference of x (in arena ax) and y (in
// ay), or "".
func different(path string, ax *model.Arena, x reflect.Value, ay *model.Arena, y reflect.Value) string {
	if x.IsValid() != y.IsValid() {
		return path + ": present on one side"
	}
	if !x.IsValid() {
		return ""
	}
	switch x.Type() {
	case valueType, recordType:
		vx, vy := x.Interface(), y.Interface()
		var a, b model.Value
		if r, ok := vx.(model.Record); ok {
			a, b = r.Value(), vy.(model.Record).Value()
		} else {
			a, b = vx.(model.Value), vy.(model.Value)
		}
		if !model.Equal(ax, a, ay, b) {
			return fmt.Sprintf("%s: interpreter %s, compiled %s", path, ax.Format(a), ay.Format(b))
		}
		return ""
	case arenaType:
		return ""
	case timeType:
		if !x.Interface().(time.Time).Equal(y.Interface().(time.Time)) {
			return path + ": times differ"
		}
		return ""
	}
	switch x.Kind() {
	case reflect.Pointer, reflect.Interface:
		if x.IsNil() || y.IsNil() {
			if x.IsNil() != y.IsNil() {
				return path + ": nil on one side"
			}
			return ""
		}
		return different(path, ax, x.Elem(), ay, y.Elem())
	case reflect.Struct:
		for i := range x.NumField() {
			f := x.Type().Field(i)
			if !f.IsExported() {
				continue
			}
			if d := different(path+"."+f.Name, ax, x.Field(i), ay, y.Field(i)); d != "" {
				return d
			}
		}
		return ""
	case reflect.Slice, reflect.Array:
		if x.Len() != y.Len() {
			return fmt.Sprintf("%s: %d against %d", path, x.Len(), y.Len())
		}
		for i := range x.Len() {
			if d := different(fmt.Sprintf("%s[%d]", path, i), ax, x.Index(i), ay, y.Index(i)); d != "" {
				return d
			}
		}
		return ""
	case reflect.Map:
		if !reflect.DeepEqual(x.Interface(), y.Interface()) {
			return path + ": maps differ"
		}
		return ""
	case reflect.Func, reflect.Chan:
		return ""
	}
	if !x.Equal(y) {
		return fmt.Sprintf("%s: interpreter %v, compiled %v", path, x, y)
	}
	return ""
}
