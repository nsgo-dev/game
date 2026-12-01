package l10n

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Placeholder describes one interpolation token in a localization template:
// plain "{name}" (Style == "") or styled "{name, style}" / "{name, style, option}".
type Placeholder struct {
	Name   string
	Style  string
	Option string
}

// Canonical returns the normalized placeholder expression without surrounding braces
// (for example "score", "gold, number", or "off, percent, 0").
func (p Placeholder) Canonical() string {
	if p.Style == "" {
		return p.Name
	}
	if p.Option == "" {
		return p.Name + ", " + p.Style
	}
	return p.Name + ", " + p.Style + ", " + p.Option
}

const fixPlaceholderStyle = `use plain {name} or {name, style[, option]} with style number, integer, percent, compact, list, or duration`

func parsePlaceholder(raw string) (Placeholder, error) {
	if !strings.ContainsRune(raw, ',') {
		return Placeholder{Name: raw}, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 3 {
		return Placeholder{}, fmt.Errorf("placeholder {%s} has too many comma-separated parts", raw)
	}
	name := strings.TrimSpace(parts[0])
	if name == "" {
		return Placeholder{}, fmt.Errorf("placeholder {%s} has an empty parameter name", raw)
	}
	style := strings.TrimSpace(parts[1])
	switch style {
	case "number", "integer", "percent", "compact", "list", "duration":
	default:
		return Placeholder{}, fmt.Errorf("placeholder {%s} has unknown style %q (want number, integer, percent, compact, list, or duration)", raw, style)
	}
	var opt string
	if len(parts) == 3 {
		opt = strings.TrimSpace(parts[2])
		if opt == "" {
			return Placeholder{}, fmt.Errorf("placeholder {%s} has an empty style option", raw)
		}
		normOpt, err := validatePlaceholderOption(raw, style, opt)
		if err != nil {
			return Placeholder{}, err
		}
		opt = normOpt
	}
	return Placeholder{Name: name, Style: style, Option: opt}, nil
}

func validatePlaceholderOption(raw, style, opt string) (string, error) {
	switch style {
	case "number", "percent", "compact":
		tokens := strings.Fields(opt)
		hasDecimals := false
		decimals := 0
		latin := false
		for _, tok := range tokens {
			if tok == "latin" {
				if latin {
					return "", fmt.Errorf("placeholder {%s} repeats option %q", raw, tok)
				}
				latin = true
				continue
			}
			n, ok := parseDecimalCount(tok)
			if !ok {
				return "", fmt.Errorf("placeholder {%s} has invalid %s option %q (want decimal count 0-15 and/or \"latin\")", raw, style, tok)
			}
			if hasDecimals {
				return "", fmt.Errorf("placeholder {%s} specifies decimals more than once", raw)
			}
			hasDecimals = true
			decimals = n
		}
		if hasDecimals && latin {
			return strconv.Itoa(decimals) + " latin", nil
		}
		if hasDecimals {
			return strconv.Itoa(decimals), nil
		}
		if latin {
			return "latin", nil
		}
		return "", fmt.Errorf("placeholder {%s} has empty %s option", raw, style)
	case "integer", "duration":
		if opt == "latin" {
			return "latin", nil
		}
		return "", fmt.Errorf("placeholder {%s} has invalid %s option %q (want \"latin\")", raw, style, opt)
	case "list":
		if opt == "and" || opt == "or" {
			return opt, nil
		}
		return "", fmt.Errorf("placeholder {%s} has invalid list option %q (want \"and\" or \"or\")", raw, opt)
	default:
		return "", fmt.Errorf("placeholder {%s} has unknown style %q", raw, style)
	}
}

func parseDecimalCount(tok string) (int, bool) {
	if tok == "" {
		return 0, false
	}
	for i := 0; i < len(tok); i++ {
		if tok[i] < '0' || tok[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(tok)
	if err != nil || n < 0 || n > 15 {
		return 0, false
	}
	return n, true
}

// ParsePlaceholders extracts and validates every placeholder in tmpl using the
// same brace rules as Catalog.T and StripPlaceholders. Doubled braces ("{{", "}}")
// are literal braces; unclosed braces are treated as literal text.
func ParsePlaceholders(tmpl string) ([]Placeholder, error) {
	if !strings.ContainsRune(tmpl, '{') {
		return nil, nil
	}
	var out []Placeholder
	for i := 0; i < len(tmpl); {
		switch tmpl[i] {
		case '{':
			if i+1 < len(tmpl) && tmpl[i+1] == '{' {
				i += 2
				continue
			}
			end := placeholderClosingBrace(tmpl, i)
			if end > i+1 {
				ph, err := parsePlaceholder(tmpl[i+1 : end])
				if err != nil {
					return nil, err
				}
				out = append(out, ph)
				i = end + 1
				continue
			}
			i++
		case '}':
			if i+1 < len(tmpl) && tmpl[i+1] == '}' {
				i += 2
				continue
			}
			i++
		default:
			i++
		}
	}
	return out, nil
}

// placeholderClosingBrace finds the index of '}' closing a placeholder starting
// at tmpl[open] == '{', returning -1 if a nested '{', newline, or end of string
// comes first.
func placeholderClosingBrace(tmpl string, open int) int {
	for j := open + 1; j < len(tmpl); j++ {
		switch tmpl[j] {
		case '}':
			return j
		case '{', '\n', '\r':
			return -1
		}
	}
	return -1
}

func validateTemplatePlaceholders(tmpl string) error {
	_, err := ParsePlaceholders(tmpl)
	return err
}

func placeholderNumberOptions(opt string, defaultLatin bool) []NumberOption {
	var opts []NumberOption
	latin := defaultLatin
	for _, tok := range strings.Fields(opt) {
		if tok == "latin" {
			latin = true
			continue
		}
		if n, err := strconv.Atoi(tok); err == nil && n >= 0 {
			opts = append(opts, Decimals(n))
		}
	}
	if latin {
		opts = append(opts, LatinDigits())
	}
	return opts
}

func formatStyledArg(locale string, ph Placeholder, val any, defaultLatin bool) string {
	switch ph.Style {
	case "":
		return formatArgValue(val)
	case "number":
		opts := placeholderNumberOptions(ph.Option, defaultLatin)
		cfg := applyNumberOptions(opts)
		if !cfg.hasDecimals {
			if iv, ok := asInt64(val); ok {
				return FormatInteger(locale, iv, opts...)
			}
		}
		if fv, ok := asFloat64(val); ok {
			return FormatNumber(locale, fv, opts...)
		}
		return formatArgValue(val)
	case "integer":
		opts := placeholderNumberOptions(ph.Option, defaultLatin)
		if iv, ok := asInt64(val); ok {
			return FormatInteger(locale, iv, opts...)
		}
		if fv, ok := asFloat64(val); ok {
			if s, nonFin := formatNonFinite(fv); nonFin {
				return s
			}
			return FormatNumber(locale, math.Round(fv), append(opts, Decimals(0))...)
		}
		return formatArgValue(val)
	case "percent":
		opts := placeholderNumberOptions(ph.Option, defaultLatin)
		if fv, ok := asFloat64(val); ok {
			return FormatPercent(locale, fv, opts...)
		}
		return formatArgValue(val)
	case "compact":
		opts := placeholderNumberOptions(ph.Option, defaultLatin)
		if fv, ok := asFloat64(val); ok {
			return FormatCompact(locale, fv, opts...)
		}
		return formatArgValue(val)
	case "list":
		items, ok := asStringSlice(val)
		if !ok {
			return formatArgValue(val)
		}
		if ph.Option == "or" {
			return FormatListOr(locale, items)
		}
		return FormatList(locale, items)
	case "duration":
		opts := placeholderNumberOptions(ph.Option, defaultLatin)
		if d, ok := asDuration(val); ok {
			return FormatDuration(locale, d, opts...)
		}
		return formatArgValue(val)
	default:
		return formatArgValue(val)
	}
}

func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		if uint64(x) <= math.MaxInt64 {
			return int64(x), true
		}
	case uint8:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		if x <= math.MaxInt64 {
			return int64(x), true
		}
	}
	return 0, false
}

func asFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	default:
		return 0, false
	}
}

func asStringSlice(v any) ([]string, bool) {
	switch x := v.(type) {
	case []string:
		return x, true
	case []any:
		out := make([]string, len(x))
		for i, item := range x {
			out[i] = formatArgValue(item)
		}
		return out, true
	case string:
		return []string{x}, true
	default:
		return nil, false
	}
}

func asDuration(v any) (time.Duration, bool) {
	const (
		maxDurationSec = math.MaxInt64 / int64(time.Second)
		minDurationSec = math.MinInt64 / int64(time.Second)
	)
	if d, ok := v.(time.Duration); ok {
		return d, true
	}
	if iv, ok := asInt64(v); ok {
		if iv > maxDurationSec || iv < minDurationSec {
			return 0, false
		}
		return time.Duration(iv) * time.Second, true
	}
	if fv, ok := asFloat64(v); ok {
		if math.IsNaN(fv) || math.IsInf(fv, 0) {
			return 0, false
		}
		if fv > float64(maxDurationSec) || fv < float64(minDurationSec) {
			return 0, false
		}
		return time.Duration(fv * float64(time.Second)), true
	}
	return 0, false
}

// PlaceholderStyleMismatch reports a placeholder whose style (plain "" vs
// "number", "integer", "percent", "compact", "list", or "duration") differs
// between locales for the same message key.
type PlaceholderStyleMismatch struct {
	Key            string
	Placeholder    string
	BaseLocale     string
	BaseStyle      string
	Locale         string
	Style          string
	IsPlural       bool
	PluralCategory PluralCategory
}

// DisplayStyle returns "plain" when style is empty, otherwise style.
func DisplayStyle(style string) string {
	if style == "" {
		return "plain"
	}
	return style
}

// CheckPlaceholderStyles compares placeholder styles for every string and plural
// key across tables and returns every mismatch where the same placeholder name
// uses a different style in another locale (or across forms of the same plural key).
// Style options such as "latin" or decimal counts are not treated as style mismatches.
// Results are sorted deterministically by Locale, Key, IsPlural, PluralCategory, and Placeholder.
func CheckPlaceholderStyles(tables ...*StringTable) []PlaceholderStyleMismatch {
	type mergedLocale struct {
		strings map[string]string
		plurals map[string]PluralForms
	}
	byLocale := make(map[string]*mergedLocale)
	stringKeys := make(map[string]struct{})
	pluralKeys := make(map[string]struct{})

	for _, t := range tables {
		if t == nil {
			continue
		}
		loc := NormalizeLocale(t.Locale)
		if loc == "" {
			continue
		}
		ml := byLocale[loc]
		if ml == nil {
			ml = &mergedLocale{
				strings: make(map[string]string),
				plurals: make(map[string]PluralForms),
			}
			byLocale[loc] = ml
		}
		for k, v := range t.Strings {
			ml.strings[k] = v
			stringKeys[k] = struct{}{}
		}
		for k, pf := range t.Plurals {
			ml.plurals[k] = pf
			pluralKeys[k] = struct{}{}
		}
	}

	locales := make([]string, 0, len(byLocale))
	for loc := range byLocale {
		locales = append(locales, loc)
	}
	slices.Sort(locales)
	// Prefer "en" as the reference locale when present so messages are natural and stable.
	if idx := slices.Index(locales, "en"); idx > 0 {
		locales = append([]string{"en"}, append(locales[:idx], locales[idx+1:]...)...)
	}

	type baseEntry struct {
		locale string
		style  string
	}
	var mismatches []PlaceholderStyleMismatch

	// Check string keys.
	for _, key := range sortedKeys(stringKeys) {
		baseByName := map[string]baseEntry{}
		for _, loc := range locales {
			tmpl, ok := byLocale[loc].strings[key]
			if !ok {
				continue
			}
			phs, err := ParsePlaceholders(tmpl)
			if err != nil {
				continue
			}
			seenMismatch := map[string]bool{}
			for _, ph := range phs {
				base, exists := baseByName[ph.Name]
				if !exists {
					baseByName[ph.Name] = baseEntry{locale: loc, style: ph.Style}
					continue
				}
				if ph.Style != base.style && !seenMismatch[ph.Name] {
					seenMismatch[ph.Name] = true
					mismatches = append(mismatches, PlaceholderStyleMismatch{
						Key:         key,
						Placeholder: ph.Name,
						BaseLocale:  base.locale,
						BaseStyle:   base.style,
						Locale:      loc,
						Style:       ph.Style,
					})
				}
			}
		}
	}

	// Check plural keys.
	for _, key := range sortedKeys(pluralKeys) {
		baseByName := map[string]baseEntry{}
		for _, loc := range locales {
			pf, ok := byLocale[loc].plurals[key]
			if !ok {
				continue
			}
			pf.EachForm(func(cat PluralCategory, tmpl string) {
				phs, err := ParsePlaceholders(tmpl)
				if err != nil {
					return
				}
				seenMismatch := map[string]bool{}
				for _, ph := range phs {
					base, exists := baseByName[ph.Name]
					if !exists {
						baseByName[ph.Name] = baseEntry{locale: loc, style: ph.Style}
						continue
					}
					if ph.Style != base.style && !seenMismatch[ph.Name] {
						seenMismatch[ph.Name] = true
						mismatches = append(mismatches, PlaceholderStyleMismatch{
							Key:            key,
							Placeholder:    ph.Name,
							BaseLocale:     base.locale,
							BaseStyle:      base.style,
							Locale:         loc,
							Style:          ph.Style,
							IsPlural:       true,
							PluralCategory: cat,
						})
					}
				}
			})
		}
	}

	slices.SortFunc(mismatches, func(a, b PlaceholderStyleMismatch) int {
		return cmp.Or(
			cmp.Compare(a.Locale, b.Locale),
			cmp.Compare(a.Key, b.Key),
			cmp.Compare(boolInt(a.IsPlural), boolInt(b.IsPlural)),
			cmp.Compare(a.PluralCategory, b.PluralCategory),
			cmp.Compare(a.Placeholder, b.Placeholder),
		)
	})
	return mismatches
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
