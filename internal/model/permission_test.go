package model

import "testing"

// TestOldPermission: a renamed method keeps its type's old permission; a
// method moved from another type of its context keeps that type's.
func TestOldPermission(t *testing.T) {
	ride := &TypeInfo{Name: "Reporting.RideLine"}
	for _, c := range []struct {
		t    *TypeInfo
		was  string
		want string
	}{
		{ride, "", ""},
		{ride, "Daily", "Reporting.RideLine.Daily"},
		{ride, "RideDay.Days", "Reporting.RideDay.Days"},
		{&TypeInfo{Name: "Desk"}, "Tally.Count", "Tally.Count"},
	} {
		if got := OldPermission(c.t, &MethodInfo{Name: "Days", Was: c.was}); got != c.want {
			t.Errorf("%s was %q: %q, want %q", c.t.Name, c.was, got, c.want)
		}
	}
	s := &Schema{Permissions: []string{"Reporting.RideLine.Days"}}
	held := map[string]bool{"Reporting.RideDay.Days": true}
	if !s.Permits(held, ride, &MethodInfo{Name: "Days", Was: "RideDay.Days"}) {
		t.Error("the old permission of a moved query does not admit it")
	}
}
