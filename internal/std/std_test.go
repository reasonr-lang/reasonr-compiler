package std_test

import (
	"regexp"
	"slices"
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/format"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/std"
)

// TestFormatted: the catalog and the role traits parse without errors and
// are already formatted.
func TestFormatted(t *testing.T) {
	for name, src := range map[string][]byte{std.UIName: std.UI, std.RolesName: std.Roles} {
		out, diags := format.Source(source.NewFileSet(), name, src)
		for _, d := range diags {
			t.Errorf("%s: %v", name, d)
		}
		if string(out) != string(src) {
			t.Errorf("%s is not formatted:\n%s", name, out)
		}
	}
}

// TestRuntimeTexts: the runtime's texts parse, and each language gives
// every English text with the same placeholders.
func TestRuntimeTexts(t *testing.T) {
	all := std.RuntimeTexts()
	en := all["en"]
	if len(en) < 50 || en["ui.signIn"] != "Sign in" {
		t.Fatalf("en: %d texts, ui.signIn %q", len(en), en["ui.signIn"])
	}
	holes := regexp.MustCompile(`\{\w+\}`)
	for lang, texts := range all {
		for k, v := range en {
			tr, ok := texts[k]
			if !ok {
				t.Errorf("%s: no %s", lang, k)
				continue
			}
			want, got := holes.FindAllString(v, -1), holes.FindAllString(tr, -1)
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(want, got) {
				t.Errorf("%s %s: placeholders %v, want %v", lang, k, got, want)
			}
		}
	}
}
