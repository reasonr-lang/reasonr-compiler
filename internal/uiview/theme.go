package uiview

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ThemeColors are the colour tokens of a theme.
var ThemeColors = []string{"primary", "background", "surface", "text", "muted", "danger", "success", "warning", "line"}

// themeOther are its other tokens.
var themeOther = []string{"font", "radius", "density"}

// ThemeProblems checks a theme (plan 0053, U3): its tokens' names and
// values, and the contrast of its text WCAG AA asks — text on the
// background and on the surface 4.5:1, muted text and white on the
// primary colour (a button's label) 3:1 — in the light theme and the dark.
func ThemeProblems(t *Theme) []string {
	var out []string
	for _, set := range []struct {
		name   string
		tokens map[string]string
		colors bool
	}{{"", t.Tokens, false}, {"dark.", t.Dark, true}} {
		keys := make([]string, 0, len(set.tokens))
		for k := range set.tokens {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := set.tokens[k]
			switch {
			case contains(ThemeColors, k):
				if _, err := ParseColor(v); err != nil {
					out = append(out, fmt.Sprintf("%s%s: %v", set.name, k, err))
				}
			case set.colors:
				out = append(out, fmt.Sprintf("%s%s: the dark theme overrides colours only: %s", set.name, k, strings.Join(ThemeColors, ", ")))
			case k == "radius":
				if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 32 {
					out = append(out, fmt.Sprintf("radius: %q is not pixels from 0 to 32", v))
				}
			case k == "density":
				if v != "compact" && v != "comfortable" {
					out = append(out, fmt.Sprintf("density: %q is compact or comfortable", v))
				}
			case k == "font":
			default:
				out = append(out, fmt.Sprintf("%s: not a token: %s", k, strings.Join(append(append([]string{}, ThemeColors...), themeOther...), ", ")))
			}
		}
	}
	light := map[string]string{"background": "#ffffff", "surface": "#ffffff", "text": "#1f1f1f", "muted": "#6b7280", "primary": "#2f6fed"}
	dark := map[string]string{"background": "#141414", "surface": "#1f1f1f", "text": "#e8e8e8", "muted": "#a3a3a3", "primary": "#4f8cff"}
	for k, v := range t.Tokens {
		light[k] = v
		if !contains([]string{"background", "surface", "text", "muted"}, k) {
			dark[k] = v
		}
	}
	for k, v := range t.Dark {
		dark[k] = v
	}
	for _, mode := range []struct {
		name string
		c    map[string]string
	}{{"", light}, {"dark ", dark}} {
		if len(t.Dark) == 0 && mode.name != "" && !anyOf(t.Tokens, "background", "surface", "text") {
			continue // the catalog's own dark colours
		}
		for _, pair := range []struct {
			fg, bg string
			want   float64
		}{{"text", "background", 4.5}, {"text", "surface", 4.5}, {"muted", "background", 3}, {"#ffffff", "primary", 3}} {
			fg, bg := mode.c[pair.fg], mode.c[pair.bg]
			name := pair.fg
			if strings.HasPrefix(pair.fg, "#") {
				fg, name = pair.fg, "white"
			}
			r, err := Contrast(fg, bg)
			if err != nil {
				continue // reported above
			}
			if r < pair.want {
				out = append(out, fmt.Sprintf("%s%s on %s is %.2f:1, WCAG AA needs %.1f:1", mode.name, name, pair.bg, r, pair.want))
			}
		}
	}
	return out
}

func anyOf(m map[string]string, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

// ParseColor reads #rgb or #rrggbb as red, green and blue from 0 to 1.
func ParseColor(s string) ([3]float64, error) {
	var c [3]float64
	h := strings.TrimPrefix(s, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if !strings.HasPrefix(s, "#") || len(h) != 6 {
		return c, fmt.Errorf("%q is not a colour #rrggbb", s)
	}
	for i := range c {
		v, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return c, fmt.Errorf("%q is not a colour #rrggbb", s)
		}
		c[i] = float64(v) / 255
	}
	return c, nil
}

// Contrast is the WCAG contrast ratio of two colours, from 1 to 21.
func Contrast(a, b string) (float64, error) {
	ca, err := ParseColor(a)
	if err != nil {
		return 0, err
	}
	cb, err := ParseColor(b)
	if err != nil {
		return 0, err
	}
	la, lb := luminance(ca), luminance(cb)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), nil
}

func luminance(c [3]float64) float64 {
	var l [3]float64
	for i, v := range c {
		if v <= 0.04045 {
			l[i] = v / 12.92
		} else {
			l[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}
