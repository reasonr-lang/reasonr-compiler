package vm

import "testing"

func TestFillICU(t *testing.T) {
	args := map[string]string{"n": "1", "m": "5", "kind": "car", "who": "Emma", "z": "0", "r": "21", "o": "3"}
	value := func(k string) (string, bool) { v, ok := args[k]; return v, ok }
	for _, c := range []struct{ lang, text, want string }{
		{"en", "Booked for {who}", "Booked for Emma"},
		{"en", "{n, plural, one {# ride} other {# rides}}", "1 ride"},
		{"en", "{m, plural, one {# ride} other {# rides}}", "5 rides"},
		{"en", "{z, plural, =0 {No rides} one {# ride} other {# rides}}", "No rides"},
		{"en", "{kind, select, car {A car for {who}} other {Something}}", "A car for Emma"},
		{"en", "{who, select, car {A car} other {{who}'s}}", "Emma's"},
		{"en", "{o, selectordinal, one {#st} two {#nd} few {#rd} other {#th}}", "3rd"},
		{"en", "{m, plural, offset:1 one {you and # other} other {you and # others}}", "you and 4 others"},
		{"ru", "{r, plural, one {# поездка} few {# поездки} many {# поездок} other {# поездки}}", "21 поездка"},
		{"ru", "{m, plural, one {# поездка} few {# поездки} many {# поездок} other {# поездки}}", "5 поездок"},
		{"de-CH", "{n, plural, one {# Fahrt} other {# Fahrten}}", "1 Fahrt"},
		{"en", "Unknown {missing}", "Unknown {missing}"},
		{"en", "{missing, plural, one {#} other {#}}", "{missing, plural, one {#} other {#}}"},
		{"en", "Rank #1", "Rank #1"},
	} {
		if got := FillLang(c.text, c.lang, value); got != c.want {
			t.Errorf("%s %q = %q, want %q", c.lang, c.text, got, c.want)
		}
	}
}

func TestPluralCategory(t *testing.T) {
	for _, c := range []struct{ lang, n, want string }{
		{"en", "1", "one"}, {"en", "1.0", "other"}, {"en", "0", "other"},
		{"fr", "0", "one"}, {"fr", "1.5", "one"}, {"fr", "2", "other"},
		{"ru", "11", "many"}, {"ru", "22", "few"}, {"ru", "1.5", "other"},
		{"pl", "1", "one"}, {"pl", "22", "few"}, {"pl", "25", "many"},
		{"cs", "3", "few"}, {"ar", "0", "zero"}, {"ar", "2", "two"}, {"ar", "105", "few"}, {"ar", "111", "many"},
		{"ja", "1", "other"}, {"he", "2", "two"},
	} {
		if got := PluralCategory(c.lang, c.n, false); got != c.want {
			t.Errorf("%s %s = %s, want %s", c.lang, c.n, got, c.want)
		}
	}
}
