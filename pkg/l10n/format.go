package l10n

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// FormatNumber formats v with decimals digits after the decimal point (0 when negative), grouping the integer digits in threes. The separators follow locale's language: "1.234,5" for de, es, it, nl, pt and tr, "1 234,5" for fr and "1,234.5" for every other language. NaN and infinities are written as "NaN", "∞" and "-∞".
func FormatNumber(locale string, v float64, decimals int) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "∞"
	case math.IsInf(v, -1):
		return "-∞"
	}
	if decimals < 0 {
		decimals = 0
	}
	group, dec := ",", "."
	lang, _, _ := strings.Cut(strings.ReplaceAll(locale, "_", "-"), "-")
	switch strings.ToLower(lang) {
	case "de", "es", "it", "nl", "pt", "tr":
		group, dec = ".", ","
	case "fr":
		group, dec = " ", ","
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	intPart, frac, hasFrac := strings.Cut(s, ".")
	sign := ""
	if rest, ok := strings.CutPrefix(intPart, "-"); ok {
		sign, intPart = "-", rest
	}
	for i := len(intPart) - 3; i > 0; i -= 3 {
		intPart = intPart[:i] + group + intPart[i:]
	}
	out := sign + intPart
	if hasFrac {
		out += dec + frac
	}
	return out
}

// FormatPercent formats a unit fraction as a localized percentage.
func FormatPercent(locale string, v float64, decimals int) string {
	return FormatNumber(locale, v*100, decimals) + "%"
}

// FormatDuration formats d as whole minutes and seconds, truncating any fraction of a second: "1分35秒" for ja and zh, "1m 35s" for every other language. A negative d is written with a leading minus sign.
func FormatDuration(locale string, d time.Duration) string {
	sign := ""
	sec := int64(d / time.Second)
	if sec < 0 {
		sign, sec = "-", -sec
	}
	m := sec / 60
	sec %= 60
	lang, _, _ := strings.Cut(strings.ReplaceAll(locale, "_", "-"), "-")
	switch strings.ToLower(lang) {
	case "ja", "zh":
		return fmt.Sprintf("%s%d分%d秒", sign, m, sec)
	}
	return fmt.Sprintf("%s%dm %ds", sign, m, sec)
}

// LanguageName returns a language's self display name for common locale tags.
func LanguageName(tag string) string {
	switch tag {
	case "en":
		return "English"
	case "de":
		return "Deutsch"
	case "fr":
		return "Français"
	case "ja":
		return "日本語"
	case "zh-Hans":
		return "简体中文"
	case "ar":
		return "العربية"
	default:
		return tag
	}
}
