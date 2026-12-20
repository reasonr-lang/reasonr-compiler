package uiview

import (
	"strings"
	"testing"
)

func TestThemeProblems(t *testing.T) {
	if r, _ := Contrast("#ffffff", "#000000"); r < 20.9 || r > 21.1 {
		t.Errorf("white on black: %.2f", r)
	}
	good := &Theme{Name: "lonestar", Tokens: map[string]string{"primary": "#b3261e", "text": "#1b1b1f", "radius": "4", "density": "compact", "font": "Georgia"}}
	if p := ThemeProblems(good); len(p) > 0 {
		t.Errorf("a good theme: %v", p)
	}
	bad := &Theme{Name: "pale", Tokens: map[string]string{"primary": "#ffd54f", "text": "#9e9e9e", "radius": "100", "shade": "x", "line": "grey"},
		Dark: map[string]string{"text": "#333333", "font": "Arial"}}
	got := strings.Join(ThemeProblems(bad), "\n")
	for _, want := range []string{"text on background is", "white on primary is", "radius:", "shade: not a token", "line: \"grey\" is not a colour", "dark.font: the dark theme overrides colours only", "dark text on background"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}
