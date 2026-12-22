package module

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// TestModuleContexts: a bounded context is one module's (RFC §23) — a
// project's file in a module's context, or two modules with one context,
// is refused; a project's own context beside a module's loads.
func TestModuleContexts(t *testing.T) {
	tmp := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	train := filepath.Join(tmp, "training")
	write(filepath.Join(train, "contexts", "Training", "model.rr"), "actor Trainee\n  id uuid\n")
	other := filepath.Join(tmp, "other")
	write(filepath.Join(other, "contexts", "Training", "model.rr"), "actor Coach\n  id uuid\n")
	proj := filepath.Join(tmp, "proj")
	write(filepath.Join(proj, "contexts", "Shop", "model.rr"), "actor Staff\n  id uuid\n")
	dep := Dep{Path: "example.test/training", Src: train}
	if _, _, err := LoadDeps(source.NewFileSet(), os.DirFS(proj), proj, []Dep{dep}, nil); err != nil {
		t.Fatalf("a project's own context: %v", err)
	}
	write(filepath.Join(proj, "contexts", "Training", "acl", "auth.acl.rr"), "acl Shop\n  actor Trainee = Shop.Staff\n")
	_, _, err := LoadDeps(source.NewFileSet(), os.DirFS(proj), proj, []Dep{dep}, nil)
	if err == nil || !strings.Contains(err.Error(), "does not add to a module's model") {
		t.Fatalf("a project's file in a module's context: %v", err)
	}
	os.RemoveAll(filepath.Join(proj, "contexts", "Training"))
	_, _, err = LoadDeps(source.NewFileSet(), os.DirFS(proj), proj, []Dep{dep, {Path: "example.test/other", Src: other}}, nil)
	if err == nil || !strings.Contains(err.Error(), "in two modules") {
		t.Fatalf("two modules with one context: %v", err)
	}
}
