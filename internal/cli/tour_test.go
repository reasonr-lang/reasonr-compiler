package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTourDraft: a lesson's steps with their ## texts become a tour's do
// steps at the places of the caller's app, and the draft compiles there; an
// unknown lesson names the model's.
func TestTourDraft(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"reasonr.yaml": "src: src\n",
		"src/contexts/Booking/model/ride.rr": `role dispatcher

aggregate Ride
  id uuid
  rider string

  @create
  @mcp("Books a ride")
  @title("Book a ride")
  command(dispatcher) Book(riderName string)
    booked(newRider: riderName)

  event booked(newRider string)
    rider = newRider
`,
		"src/contexts/Booking/screens/office.rr": `@title("Book a ride")
screen BookRide
  Form(Ride.Book)
`,
		"src/contexts/Booking/tests/ride.test.rr": `let r1 = new Ride.Id

@lesson("Taking an order by phone")
test "A dispatcher books a ride"
  when
    ## A rider calls: open Book a ride,
    ## enter the name and press Submit.
    [r1].Book(riderName: "Emma").as(dispatcher)
`,
		"src/apps/Office/app.rr": `@title("Office") @language(en)
app(dispatcher) Office
  Menu
    BookRide
`,
	}
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"tour", "draft", "--from", "Taking an order by phone", dir}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	for _, want := range []string{
		"tour TakingAnOrderByPhone(dispatcher) in Office\n",
		"  step BookRide at Ride.Book do \"A rider calls: open Book a ride, enter the name and press Submit.\"\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "src/apps/Office/tours.rr"), out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var cOut, cErr bytes.Buffer
	if code := run([]string{"check", dir}, &cOut, &cErr); code != 0 {
		t.Errorf("the draft does not compile: %s%s", cOut.String(), cErr.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"tour", "draft", "--from", "Nope", dir}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), `"Taking an order by phone"`) {
		t.Errorf("an unknown lesson: code %d %s", code, errOut.String())
	}
}
