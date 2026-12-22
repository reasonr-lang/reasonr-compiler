package compat

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

const (
	textBinds         = "binds %s now, %s before"
	textParamGone     = "parameter %s is gone"
	textParamKind     = "parameter %s is a %s now, a %s before"
	textParamType     = "parameter %s has type %s now, %s before"
	textParamOptional = "parameter %s may be absent now"
)

// CheckUI compares the primitives of a previous release's UI (reasonr build
// --dump-ui) with the new model's (compiler plan 0046, decision D5): an app
// of that release — a phone's, until its store updates it — draws the new
// screens with its own implementations of the primitives, so what they rely
// on stays: a primitive's binding, a parameter it reads and that parameter's
// kind, type and presence. A new primitive, a new parameter, a primitive
// gone is no break: the old app draws an unknown one automatically, and a
// screen no longer uses a gone one. release names the previous release in
// the messages (E1110).
func CheckUI(release string, old *model.UI, info *sema.Info) []*diag.Diagnostic {
	nu := uigen.Generate(info)
	var bag diag.Bag
	for i := range old.Primitives {
		op := &old.Primitives[i]
		np := nu.Primitive(op.Name)
		if np == nil {
			continue
		}
		decl := primitiveDecl(info, op.Name)
		at := source.Range{}
		if decl != nil {
			at = rangeOf(decl.Name)
		}
		if op.Binds != np.Binds || op.BindType != np.BindType {
			bag.Add(diag.E1110, at, op.Name, msg(textBinds, bindText(np), bindText(op)), release)
		}
		for _, opar := range op.Params {
			npar := primParam(np, opar.Name)
			pat := at
			if n := paramNode(decl, opar.Name); n != nil {
				pat = rangeOf(n)
			}
			switch {
			case npar == nil:
				if !opar.Optional {
					bag.Add(diag.E1110, at, op.Name, msg(textParamGone, opar.Name), release)
				}
			case npar.Kind != opar.Kind:
				bag.Add(diag.E1110, pat, op.Name, msg(textParamKind, opar.Name, npar.Kind, opar.Kind), release)
			case npar.Type != opar.Type || npar.Record != opar.Record || npar.FieldType != opar.FieldType:
				bag.Add(diag.E1110, pat, op.Name, msg(textParamType, opar.Name, paramType(npar), paramType(&opar)), release)
			case npar.Optional && !opar.Optional:
				bag.Add(diag.E1110, pat, op.Name, msg(textParamOptional, opar.Name), release)
			}
		}
	}
	list := bag.List()
	diag.Sort(list)
	return list
}

func primParam(p *model.UIPrimitive, name string) *model.UIPrimParam {
	for i := range p.Params {
		if p.Params[i].Name == name {
			return &p.Params[i]
		}
	}
	return nil
}

func paramType(p *model.UIPrimParam) string {
	switch {
	case p.FieldType != "":
		return p.FieldType
	case p.Record != "":
		return p.Record
	case p.Type != "":
		return p.Type
	}
	return p.Kind
}

func bindText(p *model.UIPrimitive) string {
	switch {
	case p.Binds == "":
		return "nothing"
	case p.BindType != "":
		return p.Binds + " " + p.BindType
	}
	return p.Binds
}

// primitiveDecl is the module's declaration of a primitive; nil for the
// standard catalog's or without the sources.
func primitiveDecl(info *sema.Info, name string) *ast.PrimitiveDecl {
	if info == nil || info.UI == nil {
		return nil
	}
	for _, p := range info.UI.Primitives {
		if p.Name == name {
			return p.Node
		}
	}
	return nil
}

func paramNode(d *ast.PrimitiveDecl, name string) *ast.PrimParam {
	if d == nil || d.Params == nil {
		return nil
	}
	for _, p := range d.Params.List {
		if p.Name.Name == name {
			return p
		}
	}
	return nil
}
