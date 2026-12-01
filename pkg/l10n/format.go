package l10n

//go:generate sh -c "cd ../../tools && go run ./cldrformat"

import (
	"math"
	"strings"
	"time"

	"golang.org/x/text/language"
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
	locIdx := lookupCLDRLocaleIndex(locale)
	if locIdx < 0 {
		return FormatNumber(locale, v, opts...)
	}
	scales := &cldrCompactRules[locIdx]

	exp := int(math.Floor(math.Log10(abs)))
	if exp < 3 {
		return FormatNumber(locale, v, opts...)
	}
	if exp > 14 {
		exp = 14
	}
	expIdx := exp - 3
	scale := scales[expIdx]
	if scale.divExp == 0 {
		return FormatNumber(locale, v, opts...)
	}

	cfg := applyNumberOptions(opts)
	divisor := math.Pow10(int(scale.divExp))
	scaled := v / divisor

	maxFrac := 0
	if cfg.hasDecimals {
		maxFrac = cfg.decimals
	} else if math.Abs(scaled) < 10 {
		maxFrac = 1
	}

	// Promote magnitude if rounding pushes the scaled value into the next scale
	// (for example 999,950 rounding up from 1000K to 1M).
	if exp < 14 && maxFrac <= 15 {
		pow := math.Pow10(maxFrac)
		roundedAbs := math.Round(math.Abs(scaled)*pow) / pow
		if roundedAbs*divisor >= math.Pow10(exp+1) {
			if next := scales[expIdx+1]; next.divExp > scale.divExp {
				expIdx++
				scale = next
				divisor = math.Pow10(int(scale.divExp))
				scaled = v / divisor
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

	affix := cldrCompactAffix{prefix: cldrCompactPrefix(locIdx, expIdx), suffix: scale.suffix}
	if absScaled := math.Round(math.Abs(scaled)); absScaled <= math.MaxInt32 {
		if alt, ok := cldrCompactPluralAffix(locIdx, expIdx, PluralCategoryFor(locale, int(absScaled))); ok {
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
	pat := lookupListRule(locale, &cldrListAndRules, cldrRootListAnd)
	return formatListWithPattern(pat, items)
}

// FormatListOr joins items using locale's CLDR disjunction ("or") list pattern
// (for example "A, B, or C" in en, "A, B oder C" in de).
func FormatListOr(locale string, items []string) string {
	pat := lookupListRule(locale, &cldrListOrRules, cldrRootListOr)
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

	locIdx := lookupCLDRLocaleIndex(locale)
	rules := cldrRootDuration
	if locIdx >= 0 {
		rules = cldrDurationLocaleRules[locIdx]
	}
	parts := make([]string, 0, 4)
	addUnit := func(unit int, val uint64, other string) {
		numStr := FormatInteger(locale, int64(val), opts...)
		tmpl := other
		if locIdx >= 0 {
			if alt := cldrDurationPluralForm(locIdx, unit, PluralCategoryFor(locale, int(val))); alt != "" {
				tmpl = alt
			}
		}
		parts = append(parts, strings.ReplaceAll(tmpl, "{0}", numStr))
	}
	if days > 0 {
		addUnit(0, days, rules.day)
	}
	if hours > 0 {
		addUnit(1, hours, rules.hour)
	}
	if minutes > 0 {
		addUnit(2, minutes, rules.minute)
	}
	if seconds > 0 || len(parts) == 0 {
		addUnit(3, seconds, rules.second)
	}

	out := formatListWithPattern(cldrDurationJoins[rules.join], parts)
	if neg {
		return "-" + out
	}
	return out
}

// LanguageName returns the native (self) display name of a BCP-47 locale tag
// from Unicode CLDR 48.2 (for example "日本語" for "ja", "Deutsch" for "de",
// "简体中文" for "zh-Hans", "العربية" for "ar", "हिन्दी" for "hi"). Unknown or
// empty tags are returned as their trimmed/normalized input.
func LanguageName(tag string) string {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return ""
	}
	norm := NormalizeLocale(trimmed)
	for _, k := range cldrLookupKeys(norm) {
		if idx := cldrLangTargetIndex(k); idx >= 0 {
			if name := cldrSelfLanguageNames[idx]; name != "" {
				return name
			}
		}
	}
	return norm
}

// LanguageNameIn returns the display name of tag written in displayLocale from
// Unicode CLDR 48.2 (for example LanguageNameIn("ja", "en") == "Japanese",
// LanguageNameIn("en", "ja") == "英語"). If displayLocale or tag has no entry
// in the CLDR table, it falls back to LanguageName(tag).
func LanguageNameIn(tag, displayLocale string) string {
	trimmed := strings.TrimSpace(tag)
	if trimmed == "" {
		return ""
	}
	norm := NormalizeLocale(trimmed)
	locIdx := lookupCLDRLocaleIndex(displayLocale)
	if locIdx >= 0 {
		for _, k := range cldrLookupKeys(norm) {
			if tIdx := cldrLangTargetIndex(k); tIdx >= 0 {
				if name := cldrLanguageNames[locIdx][tIdx]; name != "" {
					return name
				}
			}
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

func lookupCLDRLocaleIndex(locale string) int {
	for _, k := range cldrLookupKeys(locale) {
		if idx := cldrLocaleIndex(k); idx >= 0 {
			return idx
		}
	}
	return -1
}

func lookupListRule(locale string, table *[20]cldrListPattern, fallback cldrListPattern) cldrListPattern {
	if idx := lookupCLDRLocaleIndex(locale); idx >= 0 {
		return table[idx]
	}
	return fallback
}
