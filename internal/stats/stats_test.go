package stats

import "testing"

func TestStats(t *testing.T) {
	r, err := Of("testdata/src")
	if err != nil {
		t.Fatal(err)
	}
	if r.Total.Files != 3 || r.Total.Code != 14 || r.Total.Comments != 2 || r.Total.Blank != 4 {
		t.Fatalf("total: %+v", r.Total)
	}
	if g := r.Groups; g["program"].Code != 9 || g["tests"].Code != 3 || g["localization"].Code != 2 {
		t.Fatalf("groups: %+v", g)
	}
	if c := r.Contexts["Shop"]; c["model"].Code != 9 || c["tests"].Code != 3 || c["i18n"].Code != 2 {
		t.Fatalf("contexts: %+v", c)
	}
	k := r.Kinds
	// The aggregate owns its header and fields, the command and the event their own lines
	if k["aggregate"].Code != 3 || k["aggregate"].Decls != 1 || k["command"].Code != 2 || k["event"].Code != 2 || k["value"].Code != 2 ||
		k["field"].Decls != 3 || k["test"].Code != 3 || k["texts"].Code != 2 {
		t.Fatalf("kinds: %+v", k)
	}
	for rel, want := range map[string][2]string{
		"contexts/Shop/model/order.rr": {"Shop", "model"},
		"contexts/Shop/shop.acl.rr":    {"Shop", "acl"},
		"apps/Console/console.app.rr":  {"-", "apps"},
		"primitives/card.rr":           {"-", "primitives"},
		"contexts/Shop/test/x.test.rr": {"Shop", "tests"},
		"contexts/Shop/orders.test.rr": {"Shop", "tests"},
	} {
		if c, p := Place(rel); c != want[0] || p != want[1] {
			t.Fatalf("%s: %s %s", rel, c, p)
		}
	}
}
