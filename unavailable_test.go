package reasonr_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// noUI is a UI driver none of whose places takes the when step.
type noUI struct {
	recorder
	section reasonr.Section
}

func (d *noUI) Section(s reasonr.Section) { d.section = s }

func (d *noUI) Command(ctx context.Context, call reasonr.CommandCall) (*reasonr.Step, error) {
	if d.section == reasonr.When {
		return &reasonr.Step{Unavailable: "no transition leads to Ride.Book"}, nil
	}
	return d.recorder.Command(ctx, call)
}

// TestUnavailableWhenFirst: a then check that fails after a when step the
// UI could not take names that step as the cause, before the check.
func TestUnavailableWhenFirst(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"ride.rr": `role dispatcher

value RideCard
  rider string

aggregate Ride
  id uuid
  rider string

  @create
  @mcp(hidden)
  command(dispatcher) Book(riderName string)
    booked(riderName: riderName)

  event booked(riderName string)
    rider = riderName

  @mcp(hidden)
  query(dispatcher) Card(rideId Ride.Id) RideCard
    let r = [rideId]
    if r == none
      return RideCard(rider: "")
    return RideCard(rider: r.rider)
`,
		"ride.test.rr": `let r1 = new Ride.Id

test "A dispatcher books a ride"
  when
    [r1].Book(riderName: "Ann").as(dispatcher)
  then
    Ride.Card(rideId: r1).as(dispatcher).matches(rider: "Ann")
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
	d := &noUI{recorder: recorder{a: reasonr.NewArena()}}
	res, err := m.RunScenario(context.Background(), "A dispatcher books a ride", d, reasonr.TestOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failures) < 2 || !strings.Contains(res.Failures[0].Message, "the when step did not run through the UI") ||
		!strings.Contains(res.Failures[0].Message, "no transition leads to Ride.Book") || res.Failures[0].Line != 5 {
		t.Fatalf("the failures: %+v", res.Failures)
	}
}
