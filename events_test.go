package reasonr_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// raising is a driver whose commands raise the events script gives for
// the command's name, of the entity commanded.
type raising struct {
	recorder
	m      *reasonr.Model
	script map[string][][2]string // command → events: name, group
}

func (d *raising) Command(ctx context.Context, call reasonr.CommandCall) (*reasonr.Step, error) {
	if _, err := d.recorder.Command(ctx, call); err != nil {
		return nil, err
	}
	s := d.m.Schema()
	ti := s.Type(call.Entity)
	st := &reasonr.Step{Arena: reasonr.NewArena()}
	for _, ev := range d.script[ti.Methods[call.Command].Name] {
		_, mi := s.Method(ti.Name, ev[0])
		var args []reasonr.Value
		if ev[1] != "" {
			args = append(args, st.Arena.String(ev[1]), st.Arena.String("secret"))
		}
		st.Events = append(st.Events, reasonr.StepEvent{Type: call.Entity, ID: st.Arena.Copy(call.Arena, call.ID), Name: mi.Ref,
			Args: st.Arena.Record(0, args...)})
	}
	return st, nil
}

// TestEventChecks: then event counts the when step's events of the
// instance or of any with the written fields, exactly with count; the given
// steps' events do not count; a failure hides personal fields.
func TestEventChecks(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"member.rr": `role manager

aggregate Member
  id uuid
  groups set<string>

  @create
  @mcp(hidden)
  command(manager) Admit()
    admitted()

  @mcp(hidden)
  command(manager) Grant(group string, @sensitive note string?)
    granted(group: group, note: note)

  event admitted()
  event granted(group string, @sensitive note string?)
    groups = groups + [group]
`,
		"member.test.rr": `let m1 = new Member.Id
let m2 = new Member.Id

test "Once"
  given
    [m1].Admit().as(manager)
  when
    [m1].Grant(group: "a", note: "n").as(manager)
  then
    event([m1].granted(group: "a"), count: 1)
    event([m1].granted())
    event(Member.granted(group: "a"))
    event([m1].admitted(), count: 0)
    event([m2].granted(), count: 0)

test "Twice"
  when
    [m1].Grant(group: "a", note: "n").as(manager)
  then
    event([m1].granted(group: "a"), count: 1)

test "None of the group"
  when
    [m1].Grant(group: "a", note: "n").as(manager)
  then
    event([m1].granted(group: "b"))
`,
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := reasonr.Build(dir, reasonr.Options{Test: true})
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string, script map[string][][2]string) *reasonr.TestResult {
		t.Helper()
		d := &raising{recorder: recorder{a: reasonr.NewArena()}, m: m, script: script}
		res, err := m.RunScenario(context.Background(), name, d, reasonr.TestOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	once := map[string][][2]string{"Admit": {{"admitted", ""}}, "Grant": {{"granted", "a"}}}
	if res := run("Once", once); !res.Passed() {
		t.Fatalf("once: %+v", res.Failures)
	}
	res := run("Twice", map[string][][2]string{"Grant": {{"granted", "a"}, {"granted", "a"}}})
	if len(res.Failures) != 1 {
		t.Fatalf("twice: %+v", res.Failures)
	}
	f := res.Failures[0]
	if f.Kind != reasonr.FailEvents || f.Field != "1" || f.Message != "2" || f.Line != 20 || len(f.Actual) != 2 ||
		strings.Contains(f.Actual[0], "secret") || !strings.Contains(f.Actual[0], `granted(group: "a", note: …)`) {
		t.Fatalf("twice: %+v", f)
	}
	res = run("None of the group", once)
	if len(res.Failures) != 1 || res.Failures[0].Field != "at least 1" || res.Failures[0].Message != "0" {
		t.Fatalf("none of the group: %+v", res.Failures)
	}
}
