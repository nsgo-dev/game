package l10n

import (
	"math"
	"testing"
	"time"
)

func TestLocaleFormatting(t *testing.T) {
	for _, tc := range []struct {
		locale   string
		v        float64
		decimals int
		want     string
	}{
		{"en", 1234567, 0, "1,234,567"},
		{"en-US", -1234.5, 1, "-1,234.5"},
		{"de", 0.35, 2, "0,35"},
		{"de-DE", 1234567.891, 2, "1.234.567,89"},
		{"es", 1234.5, 1, "1.234,5"},
		{"pt_BR", 1234.5, 1, "1.234,5"},
		{"fr", 1234567.5, 1, "1 234 567,5"},
		{"ja", 123, -1, "123"},
		{"en", math.Inf(1), 0, "∞"},
		{"en", math.Inf(-1), 0, "-∞"},
		{"en", math.NaN(), 2, "NaN"},
	} {
		if got := FormatNumber(tc.locale, tc.v, tc.decimals); got != tc.want {
			t.Errorf("FormatNumber(%q, %v, %d) = %q, want %q", tc.locale, tc.v, tc.decimals, got, tc.want)
		}
	}
	if got := FormatPercent("en", .35, 0); got != "35%" {
		t.Errorf("FormatPercent = %q", got)
	}
	for _, tc := range []struct {
		locale string
		d      time.Duration
		want   string
	}{
		{"ja", 95 * time.Second, "1分35秒"},
		{"zh-Hans", 95 * time.Second, "1分35秒"},
		{"en", 95 * time.Second, "1m 35s"},
		{"en", -65 * time.Second, "-1m 5s"},
	} {
		if got := FormatDuration(tc.locale, tc.d); got != tc.want {
			t.Errorf("FormatDuration(%q, %v) = %q, want %q", tc.locale, tc.d, got, tc.want)
		}
	}
	if got := LanguageName("ja"); got != "日本語" {
		t.Errorf("LanguageName(ja) = %q", got)
	}
}
