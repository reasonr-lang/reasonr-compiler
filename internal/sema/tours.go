package sema

import (
	"fmt"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Tour is a checked tour of an app (compiler plan 0059).
type Tour struct {
	Name    string
	Node    *ast.TourDecl
	App     *App
	Title   string
	Roles   []string // the roles and actor types it is for
	First   bool     // when first visit
	Feature string   // when feature <flag>; "" — none
	Demo    string   // the demo scenario of its training tenant; "" — the context's default
	Steps   []*TourStep
}

// TourStep is a checked step: its screen and the node it is anchored to.
type TourStep struct {
	Node   *ast.TourStep
	Screen *Screen
	At     *Node // nil — the screen as a whole
	Do     bool
	Text   string
	Then   string
}

var (
	textTourApp     = "no app %s: a tour is of an app"
	textTourWho     = "%s is neither a role nor an actor of the model"
	textTourFeature = "no feature flag %s"
	textTourScreen  = "screen %s is not one of app %s's screens"
	textTourAt      = "no node of screen %s %s"
	textTourMany    = "%d nodes of screen %s %s: name one with label: \"…\""
	textTourDo      = "a step marked do waits for a command: at names a command the screen's node calls"
	textTourText    = "a step needs its text"
	textTourTwice   = "two tours are named %s"
	textTourEmpty   = "a tour needs a step"
)

// checkTours checks the model's tours against the apps and their screens:
// each step's screen is the app's, its anchor one node of it, a step that
// acts a command's.
func (c *checker) checkTours(u *UI) {
	seen := map[string]bool{}
	for _, d := range c.prog.Decls {
		td, ok := d.(*ast.TourDecl)
		if !ok {
			continue
		}
		if seen[td.Name.Name] {
			c.bag.Add(diag.E0720, rangeOf(td.Name), fmt.Sprintf(textTourTwice, td.Name.Name))
			continue
		}
		seen[td.Name.Name] = true
		t := &Tour{Name: td.Name.Name, Node: td, First: td.First}
		if td.Title != nil {
			t.Title = unquote(td.Title.Value)
		}
		if td.Demo != nil {
			t.Demo = unquote(td.Demo.Value)
		}
		if td.App != nil {
			t.App = u.apps[td.App.Name]
		}
		if t.App == nil {
			if td.App != nil {
				c.bag.Add(diag.E0720, rangeOf(td.App), fmt.Sprintf(textTourApp, td.App.Name))
			}
			continue
		}
		if td.Access != nil {
			for _, id := range td.Access.Names {
				if c.info.Roles[id.Name] == nil && !c.isActor(id) {
					c.bag.Add(diag.E0720, rangeOf(id), fmt.Sprintf(textTourWho, id.Name))
				}
				t.Roles = append(t.Roles, id.Name)
			}
		}
		if td.Feature != nil {
			// A flag by its name, as a test names it: a context's own, else
			// the model's one of that name; the tour keeps its full name, the
			// one the manifest's flags are by.
			if f := c.feature(td.Feature, td.Feature.Name); f != nil {
				t.Feature = c.info.FeatureNames[f]
			} else {
				c.bag.Add(diag.E0720, rangeOf(td.Feature), fmt.Sprintf(textTourFeature, td.Feature.Name))
				t.Feature = td.Feature.Name
			}
		}
		if len(td.Steps) == 0 {
			c.bag.Add(diag.E0720, rangeOf(td.Name), textTourEmpty)
		}
		for _, st := range td.Steps {
			if s := c.tourStep(t.App, st); s != nil {
				t.Steps = append(t.Steps, s)
			}
		}
		u.Tours = append(u.Tours, t)
	}
}

func (c *checker) tourStep(app *App, st *ast.TourStep) *TourStep {
	s := &TourStep{Node: st, Do: st.Do()}
	if st.Text != nil {
		s.Text = unquote(st.Text.Value)
	}
	if st.Then != nil {
		s.Then = unquote(st.Then.Value)
	}
	if strings.TrimSpace(s.Text) == "" {
		c.bag.Add(diag.E0720, rangeOf(st.Screen), textTourText)
	}
	for _, sc := range app.Screens {
		if sc.Name == st.Screen.Name || strings.HasSuffix(sc.Name, "."+st.Screen.Name) {
			s.Screen = sc
		}
	}
	if s.Screen == nil {
		c.bag.Add(diag.E0720, rangeOf(st.Screen), fmt.Sprintf(textTourScreen, st.Screen.Name, app.Name))
		return nil
	}
	if st.At == nil {
		if s.Do {
			c.bag.Add(diag.E0720, rangeOf(st.Screen), textTourDo)
		}
		return s
	}
	what, match := anchor(st.At)
	var found []*Node
	walkNodes(s.Screen.Nodes, func(n *Node) {
		if match(n) && (st.Label == nil || n.Label == unquote(st.Label.Value)) {
			found = append(found, n)
		}
	})
	switch len(found) {
	case 0:
		c.bag.Add(diag.E0720, rangeOf(st.At), fmt.Sprintf(textTourAt, s.Screen.Name, what))
		return nil
	case 1:
		s.At = found[0]
	default:
		c.bag.Add(diag.E0720, rangeOf(st.At), fmt.Sprintf(textTourMany, len(found), s.Screen.Name, what))
		return nil
	}
	if s.Do && (s.At.Method == nil || s.At.Method.Kind != types.Command) {
		c.bag.Add(diag.E0720, rangeOf(st.At), textTourDo)
	}
	return s
}

// anchor reads a step's at: a method (Type.Method) a node calls, or a
// field a node shows or enters.
func anchor(x ast.Expr) (string, func(*Node) bool) {
	switch x := x.(type) {
	case *ast.SelectorExpr:
		if t, ok := x.X.(*ast.Ident); ok {
			typ, method := t.Name, x.Sel.Name
			return "calls " + typ + "." + method, func(n *Node) bool {
				return n.Method != nil && n.Method.Name == method && n.Owner != nil &&
					(n.Owner.Name == typ || strings.HasSuffix(n.Owner.Name, "."+typ))
			}
		}
	case *ast.Ident:
		name := x.Name
		return "shows " + name, func(n *Node) bool { return n.Kind == NodeField && n.Field == name }
	}
	return "matches it", func(*Node) bool { return false }
}

func walkNodes(nodes []*Node, f func(*Node)) {
	for _, n := range nodes {
		f(n)
		walkNodes(n.Children, f)
	}
}

func unquote(s string) string { return strings.Trim(s, `"`) }
