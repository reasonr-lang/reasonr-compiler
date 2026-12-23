package reasonr_test

import (
	"os"
	"path/filepath"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// TestCallersTransitive: a person signed in as Ident.User acts as
// Staff.Person, and through it as Desk.Person of a context whose ACL
// names Staff.Person only.
func TestCallersTransitive(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"contexts/Ident/user.rr":      "actor User\n  id uuid\n",
		"contexts/Staff/person.rr":    "actor Person\n  id uuid\n",
		"contexts/Staff/ident.acl.rr": "acl Ident\n  actor Person = Ident.User\n",
		"contexts/Desk/person.rr":     "actor Person\n  id uuid\n\n  @mcp(hidden)\n  command(self) Hello()\n    said()\n\n  event said()\n",
		"contexts/Desk/staff.acl.rr":  "acl Staff\n  actor Person = Staff.Person\n",
	}
	for name, src := range files {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := reasonr.Build(dir, reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sc := m.Schema()
	var desk, user *reasonr.TypeInfo
	for i := range sc.Types {
		switch sc.Types[i].Name {
		case "Desk.Person":
			desk = &sc.Types[i]
		case "Ident.User":
			user = &sc.Types[i]
		}
	}
	if desk == nil || user == nil || !desk.ActsAs(user.Ref) {
		t.Fatalf("Ident.User does not act as Desk.Person: %+v", desk)
	}
}
