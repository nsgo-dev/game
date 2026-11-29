package text

import (
	"strings"
	"unicode/utf8"
)

// RichLink is a clickable link span in rich markup. Start and End are rune offsets in PlainText.
type RichLink struct {
	ID         string
	Start, End int
}

// ParseRichLinks extracts [link=id]...[/link] spans. Start and End are offsets
// in the rendered plain text, so rich-style tags and link tags do not count,
// escaped brackets count once, and icons and pauses count zero just as
// RichText.PlainText does. A link containing another link is discarded along
// with the outer link because links cannot be nested.
func ParseRichLinks(src string) []RichLink {
	var out []RichLink
	type activeLink struct {
		id       string
		start    int
		nested   bool
		nestings int
	}
	var active *activeLink
	plainOffset := 0

	for i := 0; i < len(src); {
		if src[i] != '[' {
			_, size := utf8.DecodeRuneInString(src[i:])
			if size == 0 {
				size = 1
			}
			plainOffset++
			i += size
			continue
		}

		// ParseRich turns [[ into one literal '['.
		if i+1 < len(src) && src[i+1] == '[' {
			plainOffset++
			i += 2
			continue
		}
		// Like ParseRich, a tag ends at the first ']' before any newline or nested '['; otherwise the '[' is a literal character.
		close := -1
		for j := i + 1; j < len(src); j++ {
			if src[j] == ']' {
				close = j
				break
			}
			if src[j] == '[' || src[j] == '\n' || src[j] == '\r' {
				break
			}
		}
		if close < 0 {
			plainOffset++
			i++
			continue
		}
		raw := src[i : close+1]
		inner := strings.TrimSpace(src[i+1 : close])
		if id, ok := parseRichLinkOpen(inner); ok {
			if active == nil {
				active = &activeLink{id: id, start: plainOffset}
			} else {
				active.nested = true
				active.nestings++
			}
			i = close + 1
			continue
		}
		if isRichLinkClose(inner) {
			if active != nil && active.nestings > 0 {
				active.nestings--
				i = close + 1
				continue
			}
			if active != nil {
				if !active.nested {
					out = append(out, RichLink{ID: active.id, Start: active.start, End: plainOffset})
				}
				active = nil
				i = close + 1
				continue
			}
		}

		// Valid rich tags do not contribute to PlainText. Icons and pauses are
		// also omitted by RichText.PlainText. Unknown or malformed tags remain
		// literal text, matching ParseRich's forgiving behavior.
		if _, _, ok := parseOpeningTag(inner, raw); ok {
			i = close + 1
			continue
		}
		if strings.HasPrefix(inner, "/") {
			if _, ok := parseClosingTag(strings.TrimSpace(inner[1:])); ok {
				i = close + 1
				continue
			}
		}
		if _, ok := parseClosingTag(inner); ok {
			i = close + 1
			continue
		}
		for _, r := range raw {
			_ = r
			plainOffset++
		}
		i = close + 1
	}
	// An unclosed link is malformed and is ignored, like every other unclosed
	// rich tag in ParseRich.
	return out
}

func parseRichLinkOpen(inner string) (string, bool) {
	if !strings.HasPrefix(strings.ToLower(inner), "link=") {
		return "", false
	}
	id := inner[len("link="):]
	if id == "" || strings.ContainsAny(id, "[]\r\n") {
		return "", false
	}
	return id, true
}

func isRichLinkClose(inner string) bool {
	return strings.EqualFold(strings.TrimSpace(inner), "/link")
}
