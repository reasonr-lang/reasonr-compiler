package vm

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
)

// The compiled code's check (compiler plan 0055, G1): this package's tests
// run twice — the first writes the Go code of every program a test loads
// (REASONR_VM_GENERATE=dir), the second runs every test with that code
// linked in and the machines differential (REASONR_VM_EXECUTION), so each
// of their calls runs on the interpreter and on the compiled code and the
// results are compared.

// compiledFixture generates or turns on the compiled code of a test's
// machine.
func compiledFixture(t *testing.T, bc *bytecode.Program, m *Machine) {
	t.Helper()
	if dir := os.Getenv("REASONR_VM_GENERATE"); dir != "" {
		files, err := GenerateGo(bc, GoOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for name, b := range files {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if e := os.Getenv("REASONR_VM_EXECUTION"); e != "" {
		want := map[string]Execution{"compiled": Compiled, "differential": Differential}[e]
		if err := m.SetExecution(want); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCompiledCode(t *testing.T) {
	if testing.Short() || os.Getenv("REASONR_VM_GENERATE") != "" || os.Getenv("REASONR_VM_EXECUTION") != "" {
		t.Skip("the two runs of this package's tests (not in -short)")
	}
	gen := t.TempDir()
	goTest := func(env []string, args ...string) {
		t.Helper()
		cmd := exec.Command("go", append([]string{"test", "-count=1"}, args...)...)
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go test %v: %v\n%s", args, err, out)
		}
	}
	goTest([]string{"REASONR_VM_GENERATE=" + gen}, ".")
	_, self, _, _ := runtime.Caller(0)
	overlay := map[string]map[string]string{"Replace": {}}
	entries, err := os.ReadDir(gen)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no program generated")
	}
	for _, e := range entries {
		overlay["Replace"][filepath.Join(filepath.Dir(self), e.Name())] = filepath.Join(gen, e.Name())
	}
	b, _ := json.Marshal(overlay)
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	goTest([]string{"REASONR_VM_EXECUTION=differential"}, "-overlay", path, ".")
	t.Logf("%d files of compiled code, every test equal on both", len(entries))
}
