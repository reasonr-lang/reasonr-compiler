package vm

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tycheg/reasonr-compiler/internal/model"
)

// TestArgSubjects: the personal data subjects of the arguments of requests
// and notifications are computed by paths from self (RFC §20); errors carry
// no sensitive data (E0908).
func TestArgSubjects(t *testing.T) {
	f := load(t, "testdata/pii", "")
	a := f.env.a
	str := func(s string) model.Value { return a.String(s) }
	c1, o1 := f.id("Customer", 1), f.id("Order", 1)
	subjects := func(ss []model.ArgSubject, params []model.FieldInfo) string {
		var out []string
		for _, s := range ss {
			out = append(out, fmt.Sprintf("%s=%s:%d", params[s.Arg].Name, f.s.Type(s.Subject.Type).Name, s.Subject.ID.UUID()[15]))
		}
		return strings.Join(out, " ")
	}
	method := func(t model.TypeRef, m model.MethodRef) []model.FieldInfo { return f.s.Type(t).Methods[m].Params }

	out, err := f.exec("Customer", c1, "SignUp", f.actor("Customer", c1), str("+79990001122"))
	if err != nil {
		t.Fatal(err)
	}
	w := out.Work
	if got := subjects(w.Notifications[0].Subjects, method(w.Notifications[0].Owner, w.Notifications[0].Name)); got != "text=Customer:1" {
		t.Errorf("notification: %s", got)
	}
	if got := subjects(w.Requests[0].Subjects, method(w.Requests[0].System, w.Requests[0].Request)); got != "to=Customer:1" {
		t.Errorf("SignUp request: %s", got)
	}
	out.Release()

	f.put("Order", o1, map[string]model.Value{"customer": c1, "address": str("1 Main St"), "note": str("intercom 12")})
	out, err = f.exec("Order", o1, "Dispatch", role("admin"))
	if err != nil {
		t.Fatal(err)
	}
	w = out.Work
	if got := subjects(w.Requests[0].Subjects, method(w.Requests[0].System, w.Requests[0].Request)); got != "comment=Order:1 where=Customer:1" {
		t.Errorf("Dispatch request: %s", got)
	}
	out.Release()
}
