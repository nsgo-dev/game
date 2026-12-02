package text

import "strings"

// Overrun controls how text exceeding its available width or MaxLines is represented.
type Overrun uint8

const (
	// OverrunNone leaves overflowing lines uncut (only capping line count when MaxLines > 0).
	// This is the zero value.
	OverrunNone Overrun = iota
	// OverrunClip cuts overflowing text at the available width and MaxLines without adding an ellipsis.
	OverrunClip
	// OverrunEllipsis truncates overflowing text by extended grapheme cluster and appends an ellipsis
	// ("…" when the font provides it, otherwise "...").
	OverrunEllipsis
	// OverrunWordEllipsis truncates overflowing text at the last UAX #14 break or word boundary that
	// leaves room for an ellipsis, falling back to OverrunEllipsis when the first segment alone does not fit.
	OverrunWordEllipsis
)

// String returns the canonical snake_case name of o ("none", "clip", "ellipsis", or "word_ellipsis").
func (o Overrun) String() string {
	switch o {
	case OverrunNone:
		return "none"
	case OverrunClip:
		return "clip"
	case OverrunEllipsis:
		return "ellipsis"
	case OverrunWordEllipsis:
		return "word_ellipsis"
	default:
		return "none"
	}
}

// ParseOverrun parses a canonical overrun name ("clip", "ellipsis", "word_ellipsis", or ""/"none").
func ParseOverrun(s string) (Overrun, bool) {
	switch s {
	case "", "none":
		return OverrunNone, true
	case "clip":
		return OverrunClip, true
	case "ellipsis":
		return OverrunEllipsis, true
	case "word_ellipsis":
		return OverrunWordEllipsis, true
	default:
		return OverrunNone, false
	}
}

// Ellipsize truncates text to at most max runes according to mode; text that already fits is returned unchanged.
func Ellipsize(s string, max int, mode Overrun) string {
	if max <= 0 {
		return ""
	}
	if mode == OverrunNone {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if mode == OverrunClip {
		return string(r[:max])
	}
	if max == 1 {
		return "…"
	}
	keep := max - 1
	if mode == OverrunWordEllipsis {
		for i := keep; i > 0; i-- {
			if r[i] == ' ' || r[i] == '\t' {
				if word := strings.TrimRight(string(r[:i]), " \t"); word != "" {
					return word + "…"
				}
				break
			}
		}
	}
	return string(r[:keep]) + "…"
}

// BreakLines splits text into lines of at most max runes, breaking at the last space or tab that fits and otherwise between runes, so CJK text without spaces is split rune by rune.
func BreakLines(s string, max int) []string {
	if max <= 0 {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, "\n") {
		r := []rune(p)
		for len(r) > max {
			cut := max
			for i := max; i > 0; i-- {
				if r[i-1] == ' ' || r[i-1] == '\t' {
					cut = i - 1
					break
				}
			}
			if cut <= 0 {
				cut = max
			}
			out = append(out, string(r[:cut]))
			r = r[cut:]
			for len(r) > 0 && (r[0] == ' ' || r[0] == '\t') {
				r = r[1:]
			}
		}
		out = append(out, string(r))
	}
	return out
}
