package vm

import (
	"strconv"
	"strings"
)

// Fill substitutes the {parameter} placeholders of a @title text; a
// placeholder value does not know stays as it is. An ICU argument (plan
// 0053, U1) — {count, plural, one {# ride} other {# rides}}, {kind,
// select, car {…} other {…}}, selectordinal — picks its case by English's
// rules; FillLang by a language's.
func Fill(text string, value func(name string) (string, bool)) string {
	return FillLang(text, "en", value)
}

// FillLang is Fill by the plural rules of a language (en, de-CH, ru…).
func FillLang(text, lang string, value func(name string) (string, bool)) string {
	lang, _, _ = strings.Cut(strings.ToLower(lang), "-")
	return fillICU(text, lang, value, "")
}

// fillICU fills text; hash is what # reads as inside a plural's case.
func fillICU(text, lang string, value func(name string) (string, bool), hash string) string {
	var b strings.Builder
	for {
		i := strings.IndexAny(text, "{#")
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		if text[i] == '#' {
			b.WriteString(text[:i])
			if hash != "" {
				b.WriteString(hash)
			} else {
				b.WriteByte('#')
			}
			text = text[i+1:]
			continue
		}
		j := closing(text, i)
		if j < 0 {
			b.WriteString(text)
			return b.String()
		}
		b.WriteString(text[:i])
		inner := text[i+1 : j]
		name, rest, icu := strings.Cut(inner, ",")
		name = strings.TrimSpace(name)
		if !icu {
			if v, ok := value(name); ok {
				b.WriteString(v)
			} else {
				b.WriteString("{" + inner + "}")
			}
		} else {
			b.WriteString(icuArg(name, rest, lang, value, inner, hash))
		}
		text = text[j+1:]
	}
}

// closing is the index of the brace that closes the one at i, or -1.
func closing(text string, i int) int {
	depth := 0
	for j := i; j < len(text); j++ {
		switch text[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// icuArg is an ICU argument's case filled: rest is "plural, one {…} other {…}".
func icuArg(name, rest, lang string, value func(string) (string, bool), inner, hash string) string {
	kind, rest, _ := strings.Cut(rest, ",")
	kind = strings.TrimSpace(kind)
	v, ok := value(name)
	if !ok {
		return "{" + inner + "}"
	}
	rest = strings.TrimSpace(rest)
	offset := 0.0
	if after, ok := strings.CutPrefix(rest, "offset:"); ok {
		after = strings.TrimLeft(after, " ")
		n := 0
		for n < len(after) && after[n] >= '0' && after[n] <= '9' {
			n++
		}
		offset, _ = strconv.ParseFloat(after[:n], 64)
		rest = after[n:]
	}
	cases := map[string]string{}
	for {
		rest = strings.TrimSpace(rest)
		i := strings.IndexByte(rest, '{')
		if i <= 0 {
			break
		}
		j := closing(rest, i)
		if j < 0 {
			break
		}
		key := strings.TrimSpace(rest[:i])
		cases[key] = rest[i+1 : j]
		rest = rest[j+1:]
	}
	pick := func(key string) (string, bool) {
		t, ok := cases[key]
		return t, ok
	}
	switch kind {
	case "plural", "selectordinal":
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			break
		}
		if t, ok := pick("=" + strconv.FormatFloat(n, 'f', -1, 64)); ok {
			return fillICU(t, lang, value, "")
		}
		shown := n - offset
		hash := strconv.FormatFloat(shown, 'f', -1, 64)
		cat := PluralCategory(lang, strconv.FormatFloat(shown, 'f', -1, 64), kind == "selectordinal")
		if t, ok := pick(cat); ok {
			return fillICU(t, lang, value, hash)
		}
		if t, ok := pick("other"); ok {
			return fillICU(t, lang, value, hash)
		}
	case "select":
		if t, ok := pick(v); ok {
			return fillICU(t, lang, value, hash)
		}
		if t, ok := pick("other"); ok {
			return fillICU(t, lang, value, hash)
		}
	}
	return v
}

// PluralCategory is the CLDR plural category of a number written in
// decimal digits in a language: zero, one, two, few, many or other. The
// rules are those of the languages people write texts in most; another
// language counts as English.
func PluralCategory(lang, number string, ordinal bool) string {
	number = strings.TrimPrefix(number, "-")
	ip, fp, _ := strings.Cut(number, ".")
	i, _ := strconv.ParseInt(ip, 10, 64)
	v := len(fp)
	n, _ := strconv.ParseFloat(number, 64)
	i10, i100 := i%10, i%100
	in := func(x, lo, hi int64) bool { return x >= lo && x <= hi }
	if ordinal {
		switch lang {
		case "en":
			switch {
			case i10 == 1 && i100 != 11:
				return "one"
			case i10 == 2 && i100 != 12:
				return "two"
			case i10 == 3 && i100 != 13:
				return "few"
			}
		case "fr":
			if n == 1 {
				return "one"
			}
		}
		return "other"
	}
	switch lang {
	case "ja", "zh", "ko", "vi", "th", "id", "ms":
		return "other"
	case "fr":
		if i == 0 || i == 1 {
			return "one"
		}
		if v == 0 && i != 0 && i%1000000 == 0 {
			return "many"
		}
	case "pt":
		if in(i, 0, 1) {
			return "one"
		}
	case "ru", "uk", "be":
		if v != 0 {
			return "other"
		}
		switch {
		case i10 == 1 && i100 != 11:
			return "one"
		case in(i10, 2, 4) && !in(i100, 12, 14):
			return "few"
		default:
			return "many"
		}
	case "pl":
		switch {
		case v != 0:
		case i == 1:
			return "one"
		case in(i10, 2, 4) && !in(i100, 12, 14):
			return "few"
		default:
			return "many"
		}
	case "cs", "sk":
		switch {
		case v != 0:
			return "many"
		case i == 1:
			return "one"
		case in(i, 2, 4):
			return "few"
		}
	case "ar":
		switch {
		case n == 0:
			return "zero"
		case n == 1:
			return "one"
		case n == 2:
			return "two"
		case v == 0 && in(i100, 3, 10):
			return "few"
		case v == 0 && in(i100, 11, 99):
			return "many"
		}
	case "he":
		switch {
		case i == 1 && v == 0:
			return "one"
		case i == 2 && v == 0:
			return "two"
		}
	default:
		if i == 1 && v == 0 {
			return "one"
		}
	}
	return "other"
}
