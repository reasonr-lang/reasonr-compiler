package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

// TestSuggestSensitive: the parameters not marked whose test values look
// personal, by the recognizer and the faker's kinds; a marked one and a
// free-text one are left out.
func TestSuggestSensitive(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("m.rr", `role clerk

aggregate Contact
  id uuid
  name string
  @sensitive phone string?
  city string

  @create
  @mcp(hidden)
  command(clerk) Add(contactName string, @sensitive contactPhone string?, contactCity string, @freetext remark string?)
    added(withName: contactName, withPhone: contactPhone, withCity: contactCity)

  event added(withName string, @sensitive withPhone string?, withCity string)
    name = withName
    phone = withPhone
    city = withCity
`)
	write("m.test.rr", `let c1 = new Contact.Id
let c2 = new Contact.Id

test "Contacts"
  given
    [c1].Add(contactName: "Maria Lopez", contactPhone: "+15125550101", contactCity: "Austin", remark: "call Maria").as(clerk)
  when
    [c2].Add(contactName: faker.name(), contactPhone: none, contactCity: "Dallas", remark: none).as(clerk)
`)
	mod, err := pipeline.Open(source.NewFileSet(), dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mod.Model("")
	if err != nil || m.HasErrors() {
		t.Fatalf("%v %v", err, m.Diagnostics)
	}
	analyze := func(_ context.Context, text string) ([]string, error) {
		switch {
		case strings.Contains(text, "Maria"):
			return []string{"person"}, nil
		case text == "Austin" || text == "Dallas":
			return []string{"location"}, nil
		}
		return nil, nil
	}
	got, err := SuggestSensitive(context.Background(), m.Program, m.Info, analyze)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range got {
		lines = append(lines, s.String())
	}
	text := strings.Join(lines, "\n")
	if len(got) != 2 || !strings.Contains(text, "Contact.Add.contactName: person 2 of 2") || !strings.Contains(text, "Contact.Add.contactCity: location 2 of 2") {
		t.Errorf("suggested:\n%s", text)
	}
}
