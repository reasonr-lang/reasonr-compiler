package reasonr_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	reasonr "github.com/tycheg/reasonr-compiler"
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
	if len(d.at) != 2 || d.at[0].Line != 8 || d.at[1].Line != 12 || !strings.HasSuffix(d.at[1].File, "ride.test.rr") {
		t.Fatalf("the steps' places: %+v", d.at)
	}
	if lesson.Hints[d.at[1].Line] != "Book another ride, for Ann:\nthe form opens from the menu." {
		t.Fatalf("the when step's hint: %q", lesson.Hints[d.at[1].Line])
	}
}
