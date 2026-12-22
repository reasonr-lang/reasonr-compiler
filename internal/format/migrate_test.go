package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/parser"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

func TestMigrateGo(t *testing.T) {
	src := "package x\n\nconst a = `app(dispatcher) Dispatch \"Dispatch\" auto\n`\n"
	out, n := MigrateGo([]byte(src))
	if n != 1 || !strings.Contains(string(out), "@auto") {
		t.Fatalf("%d\n%s", n, out)
	}
}

// TestMigrateCorpus: every source of the compiler's tests and examples as
// it was written in the syntax of v0.2 (testdata/migrate, before the
// commit that moved them, plan 0025) migrates without a problem into text
// the parser reads, which the formatter keeps.
func TestMigrateCorpus(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "migrate", "*.rr"))
	if err != nil || len(files) < 50 {
		t.Fatalf("the corpus: %d files, %v", len(files), err)
	}
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fset := source.NewFileSet()
		out, diags := Migrate(fset, path, src)
		if len(diags) > 0 {
			var b strings.Builder
			_ = diag.WriteText(&b, fset, diags)
			t.Errorf("%s: %s", path, b.String())
			continue
		}
		if _, diags := parser.ParseFile(source.NewFileSet(), path, out); len(diags) > 0 {
			t.Errorf("%s: the migrated text does not parse:\n%s", path, out)
			continue
		}
		if again, _ := Source(source.NewFileSet(), path, out); string(again) != string(out) {
			t.Errorf("%s: the migrated text is not formatted", path)
		}
	}
}
