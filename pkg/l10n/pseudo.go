package l10n

import (
	"strings"
	"unicode/utf8"
)

// PseudoLocale returns text with its Latin vowels replaced by accented capitals and the result wrapped in brackets, for spotting hard-coded strings, missing glyphs and clipped text in UI review. Placeholders ({name}, {name, style[, option]}), key references ({@key}), inline plural/select syntax and selectors, #, and the escaped braces {{ and }} are preserved so the result still evaluates with Catalog.Format, while literal text inside plural and select branches is pseudolocalized.
func PseudoLocale(text string) string {
	if pm, err := parseMessage(text); err == nil {
		var b strings.Builder
		b.Grow(len(text) * 2)
		b.WriteByte('[')
		pseudoMessageParts(pm.parts, false, &b)
		b.WriteByte(']')
		return b.String()
	}
	var b strings.Builder
	b.Grow(len(text) * 2)
	b.WriteByte('[')
	for i := 0; i < len(text); {
		if n := placeholderLen(text[i:]); n > 0 {
			b.WriteString(text[i : i+n])
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		switch r {
		case 'a', 'A':
			b.WriteRune('Å')
		case 'e', 'E':
			b.WriteRune('Ë')
		case 'i', 'I':
			b.WriteRune('Ï')
		case 'o', 'O':
			b.WriteRune('Ö')
		case 'u', 'U':
			b.WriteRune('Ü')
		default:
			b.WriteString(text[i : i+size])
		}
		i += size
	}
	b.WriteByte(']')
	return b.String()
}

// placeholderLen returns the length of the escaped brace or {name} placeholder that s starts with, matching StripPlaceholders, or 0 when s starts with neither.
func placeholderLen(s string) int {
	if strings.HasPrefix(s, "{{") || strings.HasPrefix(s, "}}") {
		return 2
	}
	if s == "" || s[0] != '{' {
		return 0
	}
	for j := 1; j < len(s); j++ {
		switch s[j] {
		case '}':
			if j > 1 {
				return j + 1
			}
			return 0
		case '{', '\n', '\r':
			return 0
		}
	}
	return 0
}
