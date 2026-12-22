package sema_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/genmodel"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// TestParallelBodies: bodies checked by forks in parallel give what they
// give checked one after another — the diagnostics, in order, and the
// results of every body (go test -race sees what the forks share).
// REASONR_TEST_MODEL adds a model of one's own, e.g. a product's src.
func TestParallelBodies(t *testing.T) {
	gen := t.TempDir()
	if _, err := genmodel.Generate(gen, genmodel.Options{Lines: 30_000, Seed: 7}); err != nil {
		t.Fatal(err)
	}
	dirs := []string{"../../examples/taxi/src", "../../examples/bank/src", gen}
	if dir := os.Getenv("REASONR_TEST_MODEL"); dir != "" { // a model of one's own, its modules in the cache
		dirs = append(dirs, dir)
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		t.Run(dir, func(t *testing.T) {
			check := func(chunk int) string {
				defer sema.ParallelChunk(chunk)()
				m, err := pipeline.Open(source.NewFileSet(), dir)
				if err != nil {
					t.Fatal(err)
				}
				var p *module.Program
				if p, _, err = m.Program(""); err != nil {
					t.Fatal(err)
				}
				info, diags := sema.Check(p)
				var b strings.Builder
				for _, d := range diags {
					fmt.Fprintf(&b, "%v %s %s\n", d.Range, d.Spec.Code, d.Message())
				}
				fmt.Fprintf(&b, "types %d uses %d calls %d typerefs %d typeexprs %d then %d testas %d testqueries %d match %d perf %d on %d testfeatures %d text %d agg %d/%d sorts %d roleto %d\n",
					len(info.Types), len(info.Uses), len(info.Calls), len(info.TypeRefs), len(info.TypeExprs), len(info.Then), len(info.TestAs),
					len(info.TestQueries), len(info.Match), len(info.PerfMethods), len(info.On), len(info.TestFeatures), len(info.TextMatches),
					len(info.AggSearches), len(info.AggCalls), len(info.Sorts), len(info.RoleTo))
				return b.String()
			}
			want := check(0)
			for _, chunk := range []int{1, 7, 64} {
				if got := check(chunk); got != want {
					t.Errorf("chunks of %d:\n%s\nwant (one after another):\n%s", chunk, tail(got), tail(want))
				}
			}
		})
	}
}

func tail(s string) string {
	if i := strings.LastIndex(strings.TrimSuffix(s, "\n"), "\n"); i >= 0 && len(s) > 2000 {
		return "…" + s[i:]
	}
	return s
}
