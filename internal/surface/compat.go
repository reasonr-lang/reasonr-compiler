package surface

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Change is an incompatible change of the surface: what changed and how.
type Change struct {
	Item string // a Key: "Hiring.Application.Reject"
	What string
}

// Compare lists the changes from old to cur that break a customer's
// extension built against old: an item removed, a parameter removed or
// retyped, a new required parameter, a result retyped, an enum's value or a
// value's field removed, a slot gone. Additions break nothing.
func Compare(old, cur *Surface) []Change {
	var out []Change
	add := func(item, format string, args ...any) {
		out = append(out, Change{Item: item, What: fmt.Sprintf(format, args...)})
	}
	for _, r := range old.Roles {
		if !slices.Contains(cur.Roles, r) {
			add("role "+r, "the role is gone")
		}
	}
	for _, f := range old.Features {
		if !slices.Contains(cur.Features, f) {
			add("feature "+f, "the feature flag is gone")
		}
	}
	types := map[string]*Type{}
	for i := range cur.Types {
		types[cur.Types[i].Name] = &cur.Types[i]
	}
	for _, ot := range old.Types {
		ct := types[ot.Name]
		if ct == nil {
			add(ot.Name, "the %s is gone from the surface", ot.Kind)
			continue
		}
		if ot.ID != ct.ID {
			add(ot.Name, "its identifier was %s and is %s", ot.ID, ct.ID)
		}
		for _, v := range ot.Values {
			if !slices.Contains(ct.Values, v) {
				add(ot.Name+"."+v, "the enum's value is gone")
			}
		}
		fields := map[string]Field{}
		for _, f := range ct.Fields {
			fields[f.Name] = f
		}
		for _, of := range ot.Fields {
			cf, ok := fields[of.Name]
			switch {
			case !ok:
				add(ot.Name+"."+of.Name, "the field is gone")
			case cf.Type != of.Type:
				add(ot.Name+"."+of.Name, "the field was %s and is %s", of.Type, cf.Type)
			}
		}
		methods := map[string]Method{}
		for _, m := range ct.Methods {
			methods[m.Name] = m
		}
		for _, om := range ot.Methods {
			key := ot.Name + "." + om.Name
			cm, ok := methods[om.Name]
			if !ok {
				add(key, "the %s is gone", om.Kind)
				continue
			}
			if cm.Kind != om.Kind {
				add(key, "it was a %s and is a %s", om.Kind, cm.Kind)
				continue
			}
			if om.Result != cm.Result {
				add(key, "its result was %s and is %s", om.Result, cm.Result)
			}
			params := map[string]Field{}
			for _, p := range cm.Params {
				params[p.Name] = p
			}
			was := map[string]bool{}
			for _, op := range om.Params {
				was[op.Name] = true
				cp, ok := params[op.Name]
				switch {
				case !ok:
					add(key, "parameter %s is gone", op.Name)
				case cp.Type != op.Type && !optionalOf(op.Type, cp.Type):
					add(key, "parameter %s was %s and is %s", op.Name, op.Type, cp.Type)
				}
			}
			for _, cp := range cm.Params {
				if !was[cp.Name] && !cp.Default && !strings.HasSuffix(cp.Type, "?") && cp.Type != "PageRequest" {
					add(key, "new required parameter %s %s", cp.Name, cp.Type)
				}
			}
		}
	}
	screens := map[string]*Screen{}
	for i := range cur.Screens {
		screens[cur.Screens[i].Name] = &cur.Screens[i]
	}
	for _, os := range old.Screens {
		cs := screens[os.Name]
		if cs == nil {
			add("screen "+os.Name, "the screen is gone")
			continue
		}
		for _, sl := range os.Slots {
			if !slices.Contains(cs.Slots, sl) {
				add("slot "+os.Name+"."+sl, "the slot is gone")
			}
		}
	}
	for _, a := range old.Apps {
		if !slices.Contains(cur.Apps, a) {
			add("app "+a, "the app is gone")
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Item < out[j].Item })
	return out
}

// optionalOf reports whether cur only makes old optional: a parameter a
// caller may now leave out, which breaks no call.
func optionalOf(old, cur string) bool { return cur == old+"?" }
