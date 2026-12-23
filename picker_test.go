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

  @mcp(hidden)
  query(admin) Find(text string?) list<PersonRow>
    return [Person].limit(10).select(PersonRow(personId: id, name: name))

aggregate Team
  id uuid
  members list<Person.Id>

  @create
  @mcp(hidden)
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

// TestScopeIDKept: an identifier the row gives a command, of a type the
// app offers no picker of, is passed as it is, not an input to pick.
func TestScopeIDKept(t *testing.T) {
	dir := t.TempDir()
	src := `role admin

value TeamRow
  teamId Team.Id

aggregate Team
  id uuid

  @mcp(hidden)
  query(admin) Teams() list<TeamRow>
    return [Team].limit(10).select(TeamRow(teamId: id))

aggregate Member
  id uuid
  team Team.Id?
  name string

  @create
  @mcp(hidden)
  command(admin) Add(teamId Team.Id, named string)
    added(teamId: teamId, named: named)

  event added(teamId Team.Id, named string)
    team = teamId
    name = named

screen Teams
  List(Team.Teams)
    RowActions
      Edit(Member.Add)

@title("Admin") @language(en)
app(admin) Admin
  Menu
    Teams
`
	if err := os.WriteFile(filepath.Join(dir, "team.rr"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := reasonr.Build(dir, reasonr.Options{Test: true})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	var walk func([]reasonr.UINode)
	walk = func(ns []reasonr.UINode) {
		for _, n := range ns {
			if n.Bind != nil && n.Bind.Method == "Add" {
				for _, a := range n.Bind.Args {
					if a.Name == "teamId" {
						found = true
						if a.Input || a.From != reasonr.UIFromRow {
							t.Errorf("teamId: input %v from %s, want the row's, not an input", a.Input, a.From)
						}
					}
				}
			}
			walk(n.Children)
		}
	}
	walk(m.UI().Screen("Teams").Nodes)
	if !found {
		t.Fatal("no Add with teamId")
	}
}
