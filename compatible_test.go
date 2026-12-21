package reasonr_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// TestCompatibleStopped: a field that becomes sensitive is a two-step
// change during a rollout (E1109), and a change made at once when the
// previous release is stopped (reasonrd migrate --stopped).
func TestCompatibleStopped(t *testing.T) {
	build := func(sensitive string) *reasonr.Model {
		dir := t.TempDir()
		src := "role admin\n\naggregate Person\n  id uuid\n  " + sensitive + "name string?\n\n" +
			"  @mcp(\"Join\")\n  command(admin) Join(" + sensitive + "personName string)\n    joined(personName: personName)\n\n" +
			"  event joined(" + sensitive + "personName string?)\n    name = personName\n"
		if err := os.WriteFile(filepath.Join(dir, "m.rr"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		m, err := reasonr.Build(dir, reasonr.Options{})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	old := build("").Schema()
	m := build("@sensitive ")
	if errs := m.Compatible(old); errs == nil || !strings.Contains(string(errs.Text), "E1109") {
		t.Fatalf("a rollout: %v", errs)
	}
	if errs := m.CompatibleStopped(old); errs != nil {
		t.Fatalf("stopped: %s", errs.Text)
	}
}
