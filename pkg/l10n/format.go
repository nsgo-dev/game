package l10n

//go:generate sh -c "cd ../../tools && go run ./cldrformat"

import (
	"math"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

// NumberOption configures FormatNumber, FormatInteger, FormatPercent, FormatCompact, and FormatDuration.
type NumberOption func(*numberConfig)

type numberConfig struct {
	hasDecimals bool
	decimals    int
	latinDigits bool
}

// Decimals fixes the exact number of fractional digits emitted by FormatNumber,
// FormatPercent, and FormatCompact. Negative values are clamped to 0.
func Decimals(n int) NumberOption {
	if n < 0 {
		n = 0
	}
	return func(c *numberConfig) {
		c.hasDecimals = true
		c.decimals = n
	}
}

// LatinDigits formats numbers with ASCII Latin digits (0-9) instead of the
// locale's default numbering system (for example Arabic-Indic digits in "ar").
func LatinDigits() NumberOption {
	return func(c *numberConfig) {
		c.latinDigits = true
	}
}

func applyNumberOptions(opts []NumberOption) numberConfig {
	var cfg numberConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	return cfg
}

func parseLocaleTag(locale string, latinDigits bool) language.Tag {
	norm := NormalizeLocale(locale)
	tag, err := language.Parse(norm)
	if err != nil || tag == language.Und {
		tag = language.English
	}
	if latinDigits {
		if t, err := tag.SetTypeForKey("nu", "latn"); err == nil {
			tag = t
		}
	}
	return tag
}

func formatNonFinite(v float64) (string, bool) {
	switch {
	case math.IsNaN(v):
		return "NaN", true
	case math.IsInf(v, 1):
		return "∞", true
	case math.IsInf(v, -1):
		return "-∞", true
	default:
		return "", false
	}
}

// FormatNumber formats v according to locale's CLDR decimal grouping, decimal
// separator, and default numbering system (via golang.org/x/text/number).
// Pass Decimals(n) to fix the number of fractional digits and LatinDigits() to
// keep ASCII digits 0-9. Non-finite values format as "NaN", "∞", and "-∞".
func FormatNumber(locale string, v float64, opts ...NumberOption) string {
	if s, ok := formatNonFinite(v); ok {
		return s
	}
	if v == 0 {
		v = 0 // avoid -0
	}
	cfg := applyNumberOptions(opts)
	tag := parseLocaleTag(locale, cfg.latinDigits)
	var nopts []number.Option
	if cfg.hasDecimals {
		nopts = append(nopts, number.Scale(cfg.decimals))
	}
	return message.NewPrinter(tag).Sprint(number.Decimal(v, nopts...))
}

// FormatInteger formats v with locale's CLDR integer grouping and numbering system.
// Pass LatinDigits() to keep ASCII digits 0-9.
func FormatInteger(locale string, v int64, opts ...NumberOption) string {
	cfg := applyNumberOptions(opts)
	tag := parseLocaleTag(locale, cfg.latinDigits)
	return message.NewPrinter(tag).Sprint(number.Decimal(v, number.Scale(0)))
}

// FormatPercent formats a unit fraction v (for example 0.35 for 35%) according
// to locale's CLDR percent pattern, percent sign, spacing, and numbering system.
// Pass Decimals(n) to fix fractional digits and LatinDigits() to keep ASCII digits.
func FormatPercent(locale string, v float64, opts ...NumberOption) string {
	if s, ok := formatNonFinite(v); ok {
		return s
	}
	if v == 0 {
		v = 0
	}
	cfg := applyNumberOptions(opts)
	tag := parseLocaleTag(locale, cfg.latinDigits)
	var nopts []number.Option
	if cfg.hasDecimals {
		nopts = append(nopts, number.Scale(cfg.decimals))
	}
	return message.NewPrinter(tag).Sprint(number.Percent(v, nopts...))
}

// FormatCompact formats v using CLDR 48.2 short compact decimal notation (such
// as "12K" in en, "1.2万" in ja/zh-Hans, "1,2\u00a0Mio." in de, or "1.2\u00a0लाख" in hi).
// Locales or magnitudes without a CLDR compact rule (such as thousands in de, or
// unlisted locales) fall back to plain locale grouping via FormatNumber.
func FormatCompact(locale string, v float64, opts ...NumberOption) string {
	if s, ok := formatNonFinite(v); ok {
		return s
	}
	if v == 0 {
		v = 0
	}
	abs := math.Abs(v)
	if abs < 1000 {
		return FormatNumber(locale, v, opts...)
	}
	scales, ok := lookupCompactRules(locale)
	if !ok {
		return FormatNumber(locale, v, opts...)
	}

	exp := int(math.Floor(math.Log10(abs)))
	if exp < 3 {
		return FormatNumber(locale, v, opts...)
	}
	if exp > 14 {
		exp = 14
	}
	scale := scales[exp-3]
	if scale.divisor == 0 {
		return FormatNumber(locale, v, opts...)
	}

	cfg := applyNumberOptions(opts)
	scaled := v / scale.divisor

	maxFrac := 0
	if cfg.hasDecimals {
		maxFrac = cfg.decimals
	} else if math.Abs(scaled) < 10 {
		maxFrac = 1
	}

	// Promote magnitude if rounding pushes the scaled value into the next scale
	// (for example 999,950 rounding up from 1000K to 1M).
	if exp < 14 {
		pow := math.Pow10(maxFrac)
		roundedAbs := math.Round(math.Abs(scaled)*pow) / pow
		if roundedAbs*scale.divisor >= math.Pow10(exp+1) {
			if next := scales[exp+1-3]; next.divisor > scale.divisor {
				exp++
				scale = next
				scaled = v / scale.divisor
				if !cfg.hasDecimals {
					if math.Abs(scaled) < 10 {
						maxFrac = 1
					} else {
						maxFrac = 0
					}
				}
			}
		}
	}

	affix := scale.other
	if len(scale.forms) > 0 {
		cat := PluralCategoryFor(locale, int(math.Round(math.Abs(scaled))))
		if alt, exists := scale.forms[cat]; exists {
			affix = alt
		}
	}

	tag := parseLocaleTag(locale, cfg.latinDigits)
	var nopts []number.Option
	if cfg.hasDecimals {
		nopts = append(nopts, number.Scale(cfg.decimals))
	} else {
		nopts = append(nopts, number.MaxFractionDigits(maxFrac))
	}
	numStr := message.NewPrinter(tag).Sprint(number.Decimal(scaled, nopts...))
	return affix.prefix + numStr + affix.suffix
}

// FormatList joins items using locale's CLDR conjunction ("and") list pattern
// (for example "A, B, and C" in en, "A, B und C" in de, "A、B、C" in ja).
func FormatList(locale string, items []string) string {
	pat := lookupListRule(locale, cldrListAndRules, cldrRootListAnd)
	return formatListWithPattern(pat, items)
}

// FormatListOr joins items using locale's CLDR disjunction ("or") list pattern
// (for example "A, B, or C" in en, "A, B oder C" in de).
func FormatListOr(locale string, items []string) string {
	pat := lookupListRule(locale, cldrListOrRules, cldrRootListOr)
	return formatListWithPattern(pat, items)
}

func formatListWithPattern(pat cldrListPattern, items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return applyListPair(pat.two, items[0], items[1])
	}
	acc := applyListPair(pat.end, items[len(items)-2], items[len(items)-1])
	for i := len(items) - 3; i >= 1; i-- {
		acc = applyListPair(pat.middle, items[i], acc)
	}
	return applyListPair(pat.start, items[0], acc)
}

func applyListPair(pattern, a, b string) string {
	var out strings.Builder
	out.Grow(len(pattern) + len(a) + len(b))
	for i := 0; i < len(pattern); {
		if strings.HasPrefix(pattern[i:], "{0}") {
			out.WriteString(a)
			i += 3
			continue
		}
		if strings.HasPrefix(pattern[i:], "{1}") {
			out.WriteString(b)
			i += 3
			continue
		}
		out.WriteByte(pattern[i])
		i++
	}
	return out.String()
}

// FormatDuration formats d as whole days, hours, minutes, and seconds using
// locale's CLDR short/narrow duration units and numbering system, truncating
// sub-second fractions (for example "1m 35s" in en, "1分35秒" in ja).
// Zero components are omitted unless the whole-second duration is 0 (which formats
// as 0 seconds). A negative duration is written with a single leading minus sign.
func FormatDuration(locale string, d time.Duration, opts ...NumberOption) string {
	sec := int64(d / time.Second)
	neg := sec < 0
	var abs uint64
	if neg {
		abs = uint64(-(sec + 1)) + 1
	} else {
		abs = uint64(sec)
	}

	days := abs / 86400
	abs %= 86400
	hours := abs / 3600
	abs %= 3600
	minutes := abs / 60
	seconds := abs % 60

	rules := lookupDurationRule(locale)
	parts := make([]string, 0, 4)
	addUnit := func(val uint64, forms PluralForms) {
		numStr := FormatInteger(locale, int64(val), opts...)
		tmpl := selectPluralForm(locale, int(val), forms)
		parts = append(parts, strings.ReplaceAll(tmpl, "{0}", numStr))
	}
	if days > 0 {
		addUnit(days, rules.day)
	}
	if hours > 0 {
		addUnit(hours, rules.hour)
	}
	if minutes > 0 {
		addUnit(minutes, rules.minute)
	}
	if seconds > 0 || len(parts) == 0 {
		addUnit(seconds, rules.second)
	}

	out := formatListWithPattern(rules.join, parts)
	if neg {
		return "-" + out
	}
	return out
}

// LanguageName returns the native (self) display name of a BCP-47 locale tag
// (for example "日本語" for "ja", "Deutsch" for "de", "简体中文" for "zh-Hans",
// "العربية" for "ar", "हिन्दी" for "hi"). Unknown or empty tags are returned as
// their trimmed/normalized input.
func LanguageName(tag string) string {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return ""
	}
	norm := NormalizeLocale(trimmed)
	parsed, err := language.Parse(norm)
	if err != nil || parsed == language.Und {
		return norm
	}
	if name := display.Self.Name(parsed); name != "" {
		return name
	}
	// Try base language in Self when a regional/script tag has no dedicated self entry.
	base, _ := parsed.Base()
	if baseTag, err := language.Raw.Compose(base); err == nil {
		if name := display.Self.Name(baseTag); name != "" {
			return name
		}
	}
	return norm
}

// LanguageNameIn returns the display name of tag written in displayLocale
// (for example LanguageNameIn("ja", "en") == "Japanese",
// LanguageNameIn("en", "ja") == "英語"). If displayLocale has no display table,
// it falls back to LanguageName(tag).
func LanguageNameIn(tag, displayLocale string) string {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return ""
	}
	norm := NormalizeLocale(trimmed)
	parsed, err := language.Parse(norm)
	if err != nil || parsed == language.Und {
		return norm
	}
	inTag, err := language.Parse(NormalizeLocale(displayLocale))
	if err != nil || inTag == language.Und {
		return LanguageName(norm)
	}
	if namer := display.Tags(inTag); namer != nil {
		if name := namer.Name(parsed); name != "" {
			return name
		}
	}
	if namer := display.Languages(inTag); namer != nil {
		if name := namer.Name(parsed); name != "" {
			return name
		}
	}
	return LanguageName(norm)
}

func cldrLookupKeys(locale string) []string {
	norm := NormalizeLocale(locale)
	if norm == "" {
		return nil
	}
	keys := make([]string, 0, 4)
	add := func(k string) {
		if k == "" {
			return
		}
		for _, existing := range keys {
			if existing == k {
				return
			}
		}
		keys = append(keys, k)
	}
	add(norm)
	if parsed, err := language.Parse(norm); err == nil && parsed != language.Und {
		base, _ := parsed.Base()
		script, _ := parsed.Script()
		b := base.String()
		if s := script.String(); s != "" && s != "Zzzz" {
			add(b + "-" + s)
		}
		add(b)
	}
	for tag := norm; ; {
		idx := strings.LastIndexByte(tag, '-')
		if idx < 0 {
			break
		}
		tag = tag[:idx]
		add(tag)
	}
	return keys
}

func lookupCompactRules(locale string) ([12]cldrCompactScale, bool) {
	for _, k := range cldrLookupKeys(locale) {
		if rules, ok := cldrCompactRules[k]; ok {
			return rules, true
		}
	}
	return [12]cldrCompactScale{}, false
}

func lookupListRule(locale string, table map[string]cldrListPattern, fallback cldrListPattern) cldrListPattern {
	for _, k := range cldrLookupKeys(locale) {
		if pat, ok := table[k]; ok {
			return pat
		}
	}
	return fallback
}

func lookupDurationRule(locale string) cldrDurationRules {
	for _, k := range cldrLookupKeys(locale) {
		if r, ok := cldrDurationLocaleRules[k]; ok {
			return r
		}
	}
	return cldrRootDuration
}
