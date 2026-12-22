package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// The parameters whose values look personal (plan 0054, K4): reasonr
// check --suggest-sensitive gives the strings the model's tests and demo
// data pass to its commands and queries to a recognizer — Presidio's
// analyzer — and lists the parameters not marked @sensitive whose values
// it finds personal data in, and the faker's personal kinds they take.

// Analyze finds the kinds of personal data in a text: phone, email,
// card, person… (the recognizer's, mapped to the egress guard's).
type Analyze func(ctx context.Context, text string) ([]string, error)

// Suggestion is a parameter whose values look personal.
type Suggestion struct {
	Param  string         `json:"param"` // Type.Method.param
	Kinds  map[string]int `json:"kinds"` // kind → the values it was found in
	Values int            `json:"values"`
}

// fakerKinds are the faker's functions that make personal data.
var fakerKinds = map[string]string{"phone": "phone", "name": "person", "firstName": "person", "lastName": "person", "email": "email", "address": "location", "street": "location"}

// SuggestSensitive lists the parameters not marked @sensitive whose test
// and demo values look personal, the most found first.
func SuggestSensitive(ctx context.Context, p *module.Program, info *sema.Info, analyze Analyze) ([]Suggestion, error) {
	found := map[string]*Suggestion{}
	type val struct {
		key, text string
	}
	var vals []val
	seen := map[string]bool{}
	for _, f := range p.Files {
		if !f.Test {
			continue
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			x, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			c := info.Calls[x]
			if c == nil || c.Method == nil || c.Decl == nil || x.Args == nil {
				return true
			}
			for _, a := range x.Args.Args {
				if a.Name == nil {
					continue
				}
				var prm *types.Var
				for _, v := range c.Method.Params {
					if v.Name == a.Name.Name {
						prm = v
					}
				}
				if prm == nil || prm.Personal || freeText(prm) {
					continue
				}
				key := c.Decl.Name + "." + c.Method.Name + "." + a.Name.Name
				s := found[key]
				if s == nil {
					s = &Suggestion{Param: key, Kinds: map[string]int{}}
					found[key] = s
				}
				switch v := a.Value.(type) {
				case *ast.BasicLit:
					if v.Value != "" && !seen[key+"\x00"+v.Value] {
						seen[key+"\x00"+v.Value] = true
						vals = append(vals, val{key, v.Value})
					}
				case *ast.CallExpr:
					// faker.phone(), faker.name(): the kind by the function.
					if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
						if id, ok := sel.X.(*ast.Ident); ok && id.Name == "faker" && fakerKinds[sel.Sel.Name] != "" {
							s.Kinds[fakerKinds[sel.Sel.Name]]++
							s.Values++
						}
					}
				}
			}
			return true
		})
	}
	for _, v := range vals {
		kinds, err := analyze(ctx, v.text)
		if err != nil {
			return nil, err
		}
		s := found[v.key]
		s.Values++
		for _, k := range uniq(kinds) {
			s.Kinds[k]++
		}
	}
	var out []Suggestion
	for _, s := range found {
		// A kind found in half the values at least, a name or a place in
		// two: a recognizer's NER sees a name in a single short code.
		for k, n := range s.Kinds {
			if n*2 < s.Values || (k == "person" || k == "location") && n < 2 {
				delete(s.Kinds, k)
			}
		}
		if len(s.Kinds) > 0 {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := total(out[i].Kinds), total(out[j].Kinds); a != b {
			return a > b
		}
		return out[i].Param < out[j].Param
	})
	return out, nil
}

func uniq(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// freeText: a parameter marked @freetext, scanned on its way out already.
func freeText(v *types.Var) bool {
	prm, ok := v.Node.(*ast.Param)
	return ok && prm.FreeText != nil
}

// String is a suggestion as a line: the parameter, the kinds and how many
// of its values had each.
func (s Suggestion) String() string {
	var kinds []string
	for k, n := range s.Kinds {
		kinds = append(kinds, fmt.Sprintf("%s %d of %d", k, n, s.Values))
	}
	sort.Strings(kinds)
	return s.Param + ": " + strings.Join(kinds, ", ") + " — mark it @sensitive, or @freetext if a person types it"
}
