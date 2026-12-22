package tools

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	uimodel "github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
)

// TourDraft writes a tour from a lesson (compiler plan 0059, R6): each step
// of the test marked @lesson(title) that has a ## text becomes a do step at
// the place where an app of its caller calls the step's command, the text
// the step's. The draft is for a person to edit: what it says, where it
// starts, the steps that only show; a step with no place in the caller's
// apps is said in a comment.
func TourDraft(p *module.Program, info *sema.Info, ui *uimodel.UI, title string) (string, error) {
	var lesson *ast.TestDecl
	for _, d := range p.Decls {
		if t, ok := d.(*ast.TestDecl); ok && t.Lesson != nil && unquote(t.Lesson.Value) == title {
			lesson = t
		}
	}
	if lesson == nil {
		var titles []string
		for _, d := range p.Decls {
			if t, ok := d.(*ast.TestDecl); ok && t.Lesson != nil {
				titles = append(titles, strconv.Quote(unquote(t.Lesson.Value)))
			}
		}
		if len(titles) == 0 {
			return "", fmt.Errorf("the model has no lessons (@lesson above a test)")
		}
		return "", fmt.Errorf("no lesson %q: the lessons are %s", title, strings.Join(titles, ", "))
	}
	var steps []ast.TestStep
	if lesson.Given != nil {
		steps = append(steps, lesson.Given.Steps...)
	}
	if lesson.When != nil {
		steps = append(steps, lesson.When.Steps...)
	}
	var app, who string
	var lines []string
	for _, s := range steps {
		tc, ok := s.(*ast.TestCall)
		if !ok || tc.As == nil {
			continue
		}
		hint := docIn(tc.Doc.Text(), "")
		call, _ := tc.Call.(*ast.CallExpr)
		if hint == "" || call == nil {
			continue
		}
		c := info.Calls[call]
		if c == nil || c.Method == nil || c.Decl == nil {
			continue
		}
		caller := tc.As.Name
		if acc, ok := info.TestAs[tc]; ok && acc.Actor != nil {
			caller = acc.Actor.Name
		}
		a, screen := placeFor(ui, c.Decl.Name, c.Method.Name, caller, app)
		text := strconv.Quote(strings.ReplaceAll(hint, "\n", " "))
		if a == "" {
			lines = append(lines, fmt.Sprintf("  # no app of %s calls %s.%s: %s", caller, c.Decl.Name, c.Method.Name, text))
			continue
		}
		if app == "" {
			app, who = a, caller
		}
		// The anchor names the type as its screen does, within its context.
		short := path.Ext("." + c.Decl.Name)[1:]
		lines = append(lines, fmt.Sprintf("  step %s at %s.%s do %s", screen, short, c.Method.Name, text))
	}
	if app == "" {
		return "", fmt.Errorf("the lesson %q has no step a person takes in an app: a step with its ## text and .as(...)", title)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# A draft from the lesson %q (reasonr tour draft): edit what it says,\n", title)
	fmt.Fprintf(&b, "# add the steps that only show, and when it starts (when first visit).\n")
	fmt.Fprintf(&b, "@title(%s)\n", strconv.Quote(title))
	fmt.Fprintf(&b, "tour %s(%s) in %s\n", tourName(title), who, app)
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	return b.String(), nil
}

// placeFor is the app (want, when given) of the caller with a place that
// calls Type.Method, and the place's screen by its own name.
func placeFor(ui *uimodel.UI, typ, method, caller, want string) (string, string) {
	if ui == nil {
		return "", ""
	}
	for _, a := range ui.Apps {
		if a.Module != "" || want != "" && a.Name != want {
			continue
		}
		in := false
		for _, x := range a.Actors {
			in = in || x == caller
		}
		for _, r := range a.Roles {
			in = in || r == caller
		}
		if !in {
			continue
		}
		for _, pl := range a.Places {
			if pl.Type == typ && pl.Method == method && pl.Screen != "" {
				return a.Name, path.Ext("." + pl.Screen)[1:]
			}
		}
	}
	return "", ""
}

// tourName is a lesson's title as a tour's name: "Taking an order by
// phone" — TakingAnOrderByPhone.
func tourName(title string) string {
	var b strings.Builder
	up := true
	for _, r := range title {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) && b.Len() > 0:
			if up {
				r = unicode.ToUpper(r)
			}
			b.WriteRune(r)
			up = false
		default:
			up = true
		}
	}
	if b.Len() == 0 {
		return "Draft"
	}
	return b.String()
}

func unquote(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return strings.Trim(s, `"`)
}
