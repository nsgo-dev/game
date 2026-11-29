package text

import "strings"

// Overrun controls how a line exceeding its width is represented.
type Overrun uint8

const (
	// OverrunClip cuts the text at the limit without adding an ellipsis.
	OverrunClip Overrun = iota
	// OverrunEllipsis cuts the text one rune before the limit and appends "…".
	OverrunEllipsis
	// OverrunWordEllipsis cuts the text at the last space or tab that leaves room for "…" and appends it, falling back to OverrunEllipsis when the first word alone overruns.
	OverrunWordEllipsis
)

// Ellipsize truncates text to at most max runes according to mode; text that already fits is returned unchanged.
func Ellipsize(s string, max int, mode Overrun) string {
	if max <= 0 {
		return ""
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
