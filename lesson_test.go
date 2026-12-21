package reasonr_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// stepper records the place of each step a test runs (reasonr.StepOf).
type stepper struct {
	recorder
	at []reasonr.StepAt
}

func (d *stepper) Command(ctx context.Context, call reasonr.CommandCall) (*reasonr.Step, error) {
	if at, ok := reasonr.StepOf(ctx); ok {
		d.at = append(d.at, at)
	}
	return d.recorder.Command(ctx, call)
}

func (d *stepper) Advance(ctx context.Context, dur time.Duration) (*reasonr.Step, error) {
	return d.recorder.Advance(ctx, dur)
}

// TestLessons: a lesson's title and its steps' hints by line, the courses,
// and the place of each step a driver reads from its call's context
// (compiler plan 0045).
func TestLessons(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"ride.rr": `role dispatcher

aggregate Ride
  id uuid
  rider string

  @create
  command(dispatcher) Book(riderName string)
    booked(riderName: riderName)

  event booked(riderName string)
    rider = riderName
`,
		"ride.test.rr": `let r1 = new Ride.Id
let r2 = new Ride.Id

@lesson("Booking a ride")
test "A dispatcher books two rides"
  given
    ## Book the first ride for Emma.
    [r1].Book(riderName: "Emma").as(dispatcher)
  when
    ## Book another ride, for Ann:
    ## the form opens from the menu.
    ## [de] Buchen Sie eine weitere Fahrt für Ann:
    ## das Formular öffnet sich im Menü.
    [r2].Book(riderName: "Ann").as(dispatcher)
`,
		"dispatcher.course.rr": `course "Dispatcher" (dispatcher)
  "Booking a ride"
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
	var lesson *reasonr.Scenario
	for _, s := range m.Scenarios() {
		if s.Lesson != "" {
			lesson = &s
		}
	}
	if lesson == nil || lesson.Lesson != "Booking a ride" || len(lesson.Hints) != 2 || lesson.Hints[8] != "Book the first ride for Emma." {
		t.Fatalf("the lesson: %+v", lesson)
	}
	if c := m.Courses(); len(c) != 1 || c[0].Name != "Dispatcher" || c[0].Role != "dispatcher" || strings.Join(c[0].Lessons, ",") != "Booking a ride" {
		t.Fatalf("the courses: %+v", c)
	}
	d := &stepper{recorder: recorder{a: reasonr.NewArena()}}
	res, err := m.RunScenario(context.Background(), lesson.Name, d, reasonr.TestOptions{})
	if err != nil || len(res.Failures) > 0 {
		t.Fatalf("the run: %v %v", err, res.Failures)
	}
	if len(d.at) != 2 || d.at[0].Line != 8 || d.at[1].Line != 14 || !strings.HasSuffix(d.at[1].File, "ride.test.rr") {
		t.Fatalf("the steps' places: %+v", d.at)
	}
	if lesson.Hints[d.at[1].Line] != "Book another ride, for Ann:\nthe form opens from the menu." {
		t.Fatalf("the when step's hint: %q", lesson.Hints[d.at[1].Line])
	}
	if de := lesson.Translated["de"][d.at[1].Line]; de != "Buchen Sie eine weitere Fahrt für Ann:\ndas Formular öffnet sich im Menü." {
		t.Fatalf("the German hint: %q", de)
	}
}

// TestQuestions: a state machine's guards and moves and a command's access
// make the questions, each with its right answer and its place; a course
// names an actor too.
func TestQuestions(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"job.rr": `role dispatcher
role auditor

actor Driver
  id uuid

enum JobStatus
  offered
  taken
  done

aggregate Job
  id uuid
  status JobStatus

  machine(status, [offered: [taken], taken: [done]], start: [offered])

  @create
  @mcp(hidden)
  command(dispatcher) Offer()
    opened()

  ## Take the ride
  @mcp("The driver takes the ride offered to them")
  @when(offered)
  command(Driver) Take()
    took()

  event opened()
    status = offered
  event took()
    status = taken
`,
		"job.test.rr": `let j1 = new Job.Id
let d1 = new Driver.Id

@lesson("Taking a ride")
test "A driver takes the ride offered"
  given
    [j1].Offer().as(dispatcher)
  when
    ## Press Take the ride.
    [j1].Take().as(d1)
`,
		"driver.course.rr": `course "Driver" (Driver)
  "Taking a ride"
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
	if c := m.Courses(); len(c) != 1 || c[0].Role != "Driver" {
		t.Fatalf("a course for an actor: %+v", c)
	}
	qs := m.Questions()
	byText := map[string]reasonr.Question{}
	for _, q := range qs {
		byText[q.Text] = q
		if q.Answer < 0 || q.Answer >= len(q.Choices) {
			t.Fatalf("an answer out of the choices: %+v", q)
		}
	}
	right := func(text string) string {
		q, ok := byText[text]
		if !ok {
			t.Fatalf("no question %q in %+v", text, qs)
		}
		return q.Choices[q.Answer]
	}
	if r := right("A job is offered. Can “Take the ride” be done?"); r != "Yes" {
		t.Errorf("an admitted state: %q", r)
	}
	if r := right("A job is taken. Can “Take the ride” be done?"); r != "No: it is refused in this state" {
		t.Errorf("a refused state: %q", r)
	}
	if r := right("A job is offered. Which can it be next?"); r != "taken" {
		t.Errorf("the next state: %q", r)
	}
	if q := byText["Who may “Take the ride”?"]; q.Choices[q.Answer] != "Driver" || q.From != "Job.Take" || len(q.Choices) < 2 {
		t.Errorf("who may: %+v", q)
	}
	if again := m.Questions(); len(again) != len(qs) || again[0].Text != qs[0].Text || again[0].Answer != qs[0].Answer {
		t.Error("the same model gives other questions")
	}
}

// TestWords: a test's steps in words are what reasonr scenarios says of
// them, by line (plan 0057, T4).
func TestWords(t *testing.T) {
	dir := filepath.Join("examples", "taxi", "src")
	var out, errOut bytes.Buffer
	if code := reasonr.Command([]string{"scenarios", "--format", "json", dir}, &out, &errOut); code != 0 {
		t.Fatalf("scenarios: %d %s", code, errOut.String())
	}
	var scs []struct {
		Name  string
		Steps []struct {
			Said, Text string
			Line       int
		}
	}
	if err := json.Unmarshal(out.Bytes(), &scs); err != nil || len(scs) == 0 {
		t.Fatalf("scenarios: %v %s", err, out.String())
	}
	m, err := reasonr.Build(dir, reasonr.Options{Test: true})
	if err != nil {
		t.Fatal(err)
	}
	sc := scs[0]
	words := m.Words(sc.Name)
	if len(words) == 0 {
		t.Fatalf("no words for %q", sc.Name)
	}
	for _, st := range sc.Steps {
		if got := words[st.Line]; !strings.HasSuffix(got, st.Text) || !strings.HasPrefix(got, "Given") && !strings.HasPrefix(got, "When") && !strings.HasPrefix(got, "Then") && !strings.HasPrefix(got, "And") {
			t.Errorf("line %d: %q, the scenario says %q %q", st.Line, got, st.Said, st.Text)
		}
	}
	if m.Words("no such test") != nil {
		t.Error("words for a test that is not there")
	}
}
