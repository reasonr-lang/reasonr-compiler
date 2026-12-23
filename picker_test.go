package reasonr_test

import (
	"os"
	"path/filepath"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// TestEntityPickerList: an entity picker chooses a list of identifiers as
// it chooses a set, by the row field of the element's type.
func TestEntityPickerList(t *testing.T) {
	dir := t.TempDir()
	src := `role admin

value PersonRow
  personId Person.Id
  name string

aggregate Person
  id uuid
  name string

  query(admin) Find(text string?) list<PersonRow>
    return [Person].limit(10).select(PersonRow(personId: id, name: name))

aggregate Team
  id uuid
  members list<Person.Id>

  @create
  command(admin) Form(people list<Person.Id>)
    formed(people: people)

  event formed(people list<Person.Id>)
    members = people

screen Teams
  Edit(Team.Form)

@title("Admin") @language(en)
app(admin) Admin
  default(list<Person.Id>, EntityPicker(search: Person.Find(text: text), label: name))
  Menu
    Teams
`
	if err := os.WriteFile(filepath.Join(dir, "team.rr"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := reasonr.Build(dir, reasonr.Options{Test: true}); err != nil {
		t.Fatal(err)
	}
}
