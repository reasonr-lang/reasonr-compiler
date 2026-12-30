package module

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/parser"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// TestDeclarations: a package's declarations parse without their bodies,
// hold no line of a body and keep a list's search shape (plan 0068).
func TestDeclarations(t *testing.T) {
	fset := source.NewFileSet()
	m, _, err := Load(fset, filepath.Join("..", "surface", "testdata", "hire"))
	if err != nil {
		t.Fatal(err)
	}
	files := m.Declarations(true)
	if len(files) == 0 {
		t.Fatal("no declarations")
	}
	var all strings.Builder
	for _, f := range files {
		_, diags := parser.ParseDecls(source.NewFileSet().AddFile(f.Rel, []byte(f.Text)))
		for _, d := range diags {
			t.Errorf("%s: %s\n%s", f.Rel, d.Message(), f.Text)
		}
		all.WriteString(f.Text)
	}
	text := all.String()
	for _, body := range []string{"refuse(why: why)", "rejected(why: why, at: now)", "return ApplicationCard(", "candidate = name"} {
		if strings.Contains(text, body) {
			t.Errorf("a body's line %q is in the declarations:\n%s", body, text)
		}
	}
	for _, internal := range []string{"## The one refusal every channel goes through", "## An application nobody interviewed in 30 days"} {
		if strings.Contains(text, internal) {
			t.Errorf("the ## of a member outside the surface %q is in the declarations:\n%s", internal, text)
		}
	}
	for _, kept := range []string{"command(recruiter, manager) Reject(why RejectReason)", "## A recruiter refuses the candidate", "machine(stage, [", "screen ApplicationPage", "index byStage(stage)"} {
		if !strings.Contains(text, kept) {
			t.Errorf("no %q in the declarations:\n%s", kept, text)
		}
	}
}
