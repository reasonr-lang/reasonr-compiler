package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSpecs: the OpenSpec scenarios of the specs and of an open change
// traced to the tests; a removed requirement's and an archived change's
// scenarios are not.
func TestSpecs(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/HEAD", "ref: refs/heads/main\n")
	write("openspec/specs/notes/spec.md", "# Notes\n\n### Requirement: Writing\n\n#### Scenario: A note is written\n- **WHEN** a user writes\n- **THEN** it is kept\n")
	write("openspec/changes/titles/specs/notes/spec.md", "## ADDED Requirements\n\n### Requirement: Titles\n\n#### Scenario: A note has a title\n\n## REMOVED Requirements\n\n### Requirement: Old\n\n#### Scenario: The old way\n")
	write("openspec/changes/archive/2026-12-01-old/specs/notes/spec.md", "#### Scenario: Archived\n")
	write("src/m.rr", "role user\n\naggregate Note\n  id uuid\n  text string\n\n  @create\n  @mcp(hidden)\n  command(user) Write(what string)\n    written(what: what)\n\n  event written(what string)\n    text = what\n")
	write("src/m.test.rr", "let n1 = new Note.Id\n\ntest \"A note is written\"\n  when\n    [n1].Write(what: \"x\").as(user)\n\ntest \"Something else\"\n  when\n    [n1].Write(what: \"y\").as(user)\n")
	var out, errOut bytes.Buffer
	code := Run([]string{"specs", filepath.Join(dir, "src")}, &out, &errOut)
	text := out.String()
	if code != 1 || !strings.Contains(text, `the scenario "A note has a title" has no test`) || !strings.Contains(text, `the test "Something else" names no scenario`) ||
		strings.Contains(text, "The old way") || strings.Contains(text, "Archived") || !strings.Contains(text, "2 scenarios, 2 tests") {
		t.Fatalf("%d\n%s%s", code, text, errOut.String())
	}
}
