package l10n

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
)

func TestFormatNumberAndDecimals(t *testing.T) {
	cases := []struct {
		locale string
		v      float64
		opts   []NumberOption
		want   string
	}{
		// Grouping across the 7 acceptance locales.
		{"en", 1234567, nil, "1,234,567"},
		{"en-US", -1234.5, []NumberOption{Decimals(1)}, "-1,234.5"},
		{"de", 1234567, nil, "1.234.567"},
		{"de", 0.35, []NumberOption{Decimals(2)}, "0,35"},
		{"de-DE", 1234567.891, []NumberOption{Decimals(2)}, "1.234.567,89"},
		{"fr", 1234567, nil, "1\u00a0234\u00a0567"},
		{"fr", 0.35, []NumberOption{Decimals(2)}, "0,35"},
		{"ja", 1234567, nil, "1,234,567"},
		{"ja", 0.35, []NumberOption{Decimals(2)}, "0.35"},
		{"zh-Hans", 1234567, nil, "1,234,567"},
		{"zh-Hans", 0.35, []NumberOption{Decimals(2)}, "0.35"},
		{"ar", 1234567, nil, "١٬٢٣٤٬٥٦٧"},
		{"ar", 0.35, []NumberOption{Decimals(2)}, "٠٫٣٥"},
		{"ar", 1234567, []NumberOption{LatinDigits()}, "1,234,567"},
		{"ar", 0.35, []NumberOption{Decimals(2), LatinDigits()}, "0.35"},
		{"hi", 1234567, nil, "12,34,567"},
		{"hi", 0.35, []NumberOption{Decimals(2)}, "0.35"},
		{"hi-u-nu-deva", 1234567, nil, "१२,३४,५६७"},
		{"hi-u-nu-deva", 1234567, []NumberOption{LatinDigits()}, "12,34,567"},
		// Edge cases.
		{"ja", 123, []NumberOption{Decimals(-1)}, "123"},
		{"en", math.Copysign(0, -1), []NumberOption{Decimals(1)}, "0.0"},
		{"en", math.Inf(1), nil, "∞"},
		{"en", math.Inf(-1), nil, "-∞"},
		{"en", math.NaN(), []NumberOption{Decimals(2)}, "NaN"},
	}
	for _, tc := range cases {
		if got := FormatNumber(tc.locale, tc.v, tc.opts...); got != tc.want {
			t.Errorf("FormatNumber(%q, %v) = %q, want %q", tc.locale, tc.v, got, tc.want)
		}
	}
}

func TestFormatInteger(t *testing.T) {
	cases := []struct {
		locale string
		v      int64
		opts   []NumberOption
		want   string
	}{
		{"en", 1234567, nil, "1,234,567"},
		{"de", 1234567, nil, "1.234.567"},
		{"fr", 1234567, nil, "1\u00a0234\u00a0567"},
		{"ja", 1234567, nil, "1,234,567"},
		{"zh-Hans", 1234567, nil, "1,234,567"},
		{"ar", 1234567, nil, "١٬٢٣٤٬٥٦٧"},
		{"ar", 1234567, []NumberOption{LatinDigits()}, "1,234,567"},
		{"hi", 1234567, nil, "12,34,567"},
	}
	for _, tc := range cases {
		if got := FormatInteger(tc.locale, tc.v, tc.opts...); got != tc.want {
			t.Errorf("FormatInteger(%q, %d) = %q, want %q", tc.locale, tc.v, got, tc.want)
		}
	}
}

func TestFormatPercent(t *testing.T) {
	cases := []struct {
		locale string
		v      float64
		opts   []NumberOption
		want   string
	}{
		{"en", 0.35, nil, "35%"},
		{"en", 0.355, []NumberOption{Decimals(1)}, "35.5%"},
		{"de", 0.35, nil, "35\u00a0%"},
		{"de", 0.355, []NumberOption{Decimals(1)}, "35,5\u00a0%"},
		{"fr", 0.35, nil, "35\u00a0%"},
		{"fr", 0.355, []NumberOption{Decimals(1)}, "35,5\u00a0%"},
		{"ja", 0.35, nil, "35%"},
		{"zh-Hans", 0.35, nil, "35%"},
		{"ar", 0.35, nil, "٣٥٪\u061c"},
		{"ar", 0.35, []NumberOption{LatinDigits()}, "35\u200e%\u200e"},
		{"hi", 0.35, nil, "35%"},
		{"en", math.NaN(), nil, "NaN"},
	}
	for _, tc := range cases {
		if got := FormatPercent(tc.locale, tc.v, tc.opts...); got != tc.want {
			t.Errorf("FormatPercent(%q, %v) = %q, want %q", tc.locale, tc.v, got, tc.want)
		}
	}
}

func TestFormatCompact(t *testing.T) {
	cases := []struct {
		locale string
		v      float64
		opts   []NumberOption
		want   string
	}{
		{"en", 950, nil, "950"},
		{"en", 1200, nil, "1.2K"},
		{"en", 12000, nil, "12K"},
		{"en", 1200000, nil, "1.2M"},
		{"en", 999950, nil, "1M"},
		{"en", -12000, nil, "-12K"},
		// CLDR 48.2 de does not compact thousands; falls back to plain grouping, compacts millions.
		{"de", 12000, nil, "12.000"},
		{"de", 1200000, nil, "1,2\u00a0Mio."},
		{"fr", 12000, nil, "12\u00a0k"},
		{"fr", 1200000, nil, "1,2\u00a0M"},
		{"ja", 1200, nil, "1,200"},
		{"ja", 12000, nil, "1.2万"},
		{"ja", 120000000, nil, "1.2億"},
		{"zh-Hans", 12000, nil, "1.2万"},
		{"zh-Hans", 120000000, nil, "1.2亿"},
		{"zh-Hant", 12000, nil, "1.2萬"},
		{"ar", 3000, nil, "٣\u00a0آلاف"},
		{"ar", 12000, nil, "١٢\u00a0ألف"},
		{"ar", 12000, []NumberOption{LatinDigits()}, "12\u00a0ألف"},
		{"hi", 12000, nil, "12\u00a0हज़ार"},
		{"hi", 120000, nil, "1.2\u00a0लाख"},
		// Thai inherits K/M/T from root and overrides 10^9 to B in CLDR 48.2.
		{"th", 12000, nil, "12K"},
		{"th", 1200000, nil, "1.2M"},
		{"th", 1200000000, nil, "1.2B"},
		{"th", 1200000000000, nil, "1.2T"},
		// Unlisted locale falls back to plain locale grouping via x/text/number.
		{"eo", 12345, nil, "12\u00a0345"},
		// Huge values and large Decimals stay finite and never panic.
		{"en", 1e30, nil, "1,000,000,000,000,000,000T"},
	}
	for _, tc := range cases {
		if got := FormatCompact(tc.locale, tc.v, tc.opts...); got != tc.want {
			t.Errorf("FormatCompact(%q, %v) = %q, want %q", tc.locale, tc.v, got, tc.want)
		}
	}
	if got := FormatCompact("en", 999950, Decimals(400)); !strings.HasSuffix(got, "K") || strings.Contains(got, "NaN") {
		t.Errorf("FormatCompact with huge Decimals = %q", got)
	}
}

func TestFormatList(t *testing.T) {
	items3 := []string{"Ada", "Bram", "Cora"}
	items2 := []string{"Ada", "Bram"}

	cases := []struct {
		locale string
		items  []string
		want   string
	}{
		{"en", nil, ""},
		{"en", []string{"Ada"}, "Ada"},
		{"en", items2, "Ada and Bram"},
		{"en", items3, "Ada, Bram, and Cora"},
		{"de", items2, "Ada und Bram"},
		{"de", items3, "Ada, Bram und Cora"},
		{"fr", items2, "Ada et Bram"},
		{"fr", items3, "Ada, Bram et Cora"},
		{"ja", items3, "Ada、Bram、Cora"},
		{"zh-Hans", items2, "Ada和Bram"},
		{"zh-Hans", items3, "Ada、Bram和Cora"},
		{"ar", items3, "Ada وBram وCora"},
		{"hi", items2, "Ada और Bram"},
		{"hi", items3, "Ada, Bram, और Cora"},
		// Items containing placeholder-like tokens must not be re-expanded.
		{"en", []string{"{1}", "B"}, "{1} and B"},
	}
	for _, tc := range cases {
		if got := FormatList(tc.locale, tc.items); got != tc.want {
			t.Errorf("FormatList(%q, %v) = %q, want %q", tc.locale, tc.items, got, tc.want)
		}
	}
	if got := FormatListOr("en", items3); got != "Ada, Bram, or Cora" {
		t.Errorf("FormatListOr(en) = %q", got)
	}
	if got := FormatListOr("de", items3); got != "Ada, Bram oder Cora" {
		t.Errorf("FormatListOr(de) = %q", got)
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		locale string
		d      time.Duration
		opts   []NumberOption
		want   string
	}{
		{"en", 0, nil, "0s"},
		{"en", 95 * time.Second, nil, "1m 35s"},
		{"en", -65 * time.Second, nil, "-1m 5s"},
		{"en", 3665 * time.Second, nil, "1h 1m 5s"},
		{"en", 2 * time.Hour, nil, "2h"},
		{"de", 95 * time.Second, nil, "1 Min. 35 Sek."},
		{"fr", 95 * time.Second, nil, "1min 35s"},
		{"ja", 95 * time.Second, nil, "1分35秒"},
		{"zh-Hans", 95 * time.Second, nil, "1分钟35秒"},
		{"ar", 95 * time.Second, nil, "١ د و٣٥ ث"},
		{"ar", 95 * time.Second, []NumberOption{LatinDigits()}, "1 د و35 ث"},
		{"hi", 95 * time.Second, nil, "1 मि 35 से"},
	}
	for _, tc := range cases {
		if got := FormatDuration(tc.locale, tc.d, tc.opts...); got != tc.want {
			t.Errorf("FormatDuration(%q, %v) = %q, want %q", tc.locale, tc.d, got, tc.want)
		}
	}
}

func TestLanguageNames(t *testing.T) {
	selfCases := []struct {
		tag  string
		want string
	}{
		{"en", "English"},
		{"de", "Deutsch"},
		{"fr", "français"},
		{"ja", "日本語"},
		{"zh-Hans", "简体中文"},
		{"zh-Hant", "繁體中文"},
		{"zh-CN", "简体中文"},
		{"zh-TW", "繁體中文"},
		{"en-US", "English"},
		{"ar", "العربية"},
		{"hi", "हिन्दी"},
		{"xx", "xx"},
		{"", ""},
	}
	for _, tc := range selfCases {
		if got := LanguageName(tc.tag); got != tc.want {
			t.Errorf("LanguageName(%q) = %q, want %q", tc.tag, got, tc.want)
		}
	}

	inCases := []struct {
		tag, inLocale string
		want          string
	}{
		{"ja", "en", "Japanese"},
		{"de", "en", "German"},
		{"fr", "en", "French"},
		{"ar", "en", "Arabic"},
		{"hi", "en", "Hindi"},
		{"zh-Hans", "en", "Simplified Chinese"},
		{"zh-Hant", "en", "Traditional Chinese"},
		{"en", "ja", "英語"},
		{"ja", "de", "Japanisch"},
		{"ja", "zh-Hans", "日语"},
		{"ja", "zh-Hant", "日文"},
		{"ja", "xx", "日本語"},
	}
	for _, tc := range inCases {
		if got := LanguageNameIn(tc.tag, tc.inLocale); got != tc.want {
			t.Errorf("LanguageNameIn(%q, %q) = %q, want %q", tc.tag, tc.inLocale, got, tc.want)
		}
	}
}

func TestCatalogStyledPlaceholdersAndPlainCompat(t *testing.T) {
	cat := NewCatalog("en")
	enYAML := []byte(`# yaml-language-server: $schema=https://nsgo.games/schemas/l10n.v1.json
version: 1
locale: en
strings:
  hud.crit: Crit {chance, percent}
  hud.gold: 'Gold: {gold, number}'
  hud.gold.latin: 'Gold: {gold, number, latin}'
  hud.plain: 'Raw: {gold} {ratio}'
  hud.timer: 'Time: {elapsed, duration}'
  idle.rate: '{rate, compact}/s'
  party.choice: '{names, list, or}'
  party.members: '{names, list}'
  shop.discount: '{off, percent, 0}'
  stats.hp: '{hp, integer}'
plurals:
  coins:
    one: '{count, number} coin'
    other: '{count, number} coins'
`)
	if err := cat.LoadYAML(enYAML); err != nil {
		t.Fatalf("LoadYAML(en): %v", err)
	}
	// Verify lossless round-trip of styled placeholders.
	tbl, err := ParseYAML(enYAML)
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	encoded, err := EncodeYAML(tbl)
	if err != nil {
		t.Fatalf("EncodeYAML: %v", err)
	}
	if !bytes.Equal(encoded, enYAML) {
		t.Fatalf("round-trip changed YAML:\ngot:\n%s\nwant:\n%s", encoded, enYAML)
	}

	// Plain {name} preserves exact legacy Go formatting.
	if got := cat.T("de", "hud.plain", Param("gold", 1234567), Param("ratio", 0.35)); got != "Raw: 1234567 0.35" {
		t.Errorf("plain placeholder = %q, want %q", got, "Raw: 1234567 0.35")
	}

	// Styled placeholders format according to requested locale.
	if got := cat.T("en", "hud.gold", Param("gold", 1234567)); got != "Gold: 1,234,567" {
		t.Errorf("en hud.gold = %q", got)
	}
	if got := cat.T("de", "hud.gold", Param("gold", 1234567)); got != "Gold: 1.234.567" {
		t.Errorf("de hud.gold = %q", got)
	}
	if got := cat.T("ar", "hud.gold", Param("gold", 1234567)); got != "Gold: ١٬٢٣٤٬٥٦٧" {
		t.Errorf("ar hud.gold = %q", got)
	}
	if got := cat.T("ar", "hud.gold.latin", Param("gold", 1234567)); got != "Gold: 1,234,567" {
		t.Errorf("ar hud.gold.latin = %q", got)
	}
	if got := cat.T("en", "hud.crit", Param("chance", 0.35)); got != "Crit 35%" {
		t.Errorf("en hud.crit = %q", got)
	}
	if got := cat.T("fr", "shop.discount", Param("off", 0.254)); got != "25\u00a0%" {
		t.Errorf("fr shop.discount = %q", got)
	}
	if got := cat.T("ja", "idle.rate", Param("rate", 12000)); got != "1.2万/s" {
		t.Errorf("ja idle.rate = %q", got)
	}
	if got := cat.T("en", "party.members", Param("names", []string{"Ada", "Bram", "Cora"})); got != "Ada, Bram, and Cora" {
		t.Errorf("en party.members = %q", got)
	}
	if got := cat.T("de", "party.choice", Param("names", []string{"Ada", "Bram"})); got != "Ada oder Bram" {
		t.Errorf("de party.choice = %q", got)
	}
	if got := cat.T("ja", "hud.timer", Param("elapsed", 95*time.Second)); got != "Time: 1分35秒" {
		t.Errorf("ja hud.timer = %q", got)
	}
	if got := cat.T("en", "hud.timer", Param("elapsed", float32(95))); got != "Time: 1m 35s" {
		t.Errorf("en hud.timer float32 = %q", got)
	}
	if got := cat.T("en", "hud.timer", Param("elapsed", int32(95))); got != "Time: 1m 35s" {
		t.Errorf("en hud.timer int32 = %q", got)
	}
	// Out-of-range duration seconds fall back safely instead of wrapping negative.
	if got := cat.T("en", "hud.timer", Param("elapsed", 1e15)); strings.Contains(got, "-") {
		t.Errorf("en hud.timer overflow wrapped negative: %q", got)
	}
	if got := cat.T("de", "stats.hp", Param("hp", 1234.6)); got != "1.235" {
		t.Errorf("de stats.hp = %q", got)
	}
	if got := cat.Plural("en", "coins", 1200); got != "1,200 coins" {
		t.Errorf("en plural coins = %q", got)
	}

	// Catalog-wide LatinDigits option.
	cat.SetLatinDigits(true)
	if !cat.UseLatinDigits() {
		t.Fatal("UseLatinDigits() = false, want true")
	}
	if got := cat.T("ar", "hud.gold", Param("gold", 1234567)); got != "Gold: 1,234,567" {
		t.Errorf("ar hud.gold with catalog LatinDigits = %q", got)
	}

	// StripPlaceholders and PseudoLocale preserve styled placeholders intact.
	if got := StripPlaceholders("Gold: {gold, number}"); got != "Gold: " {
		t.Errorf("StripPlaceholders = %q", got)
	}
	if got := PseudoLocale("Gold: {gold, number}"); got != "[GÖld: {gold, number}]" {
		t.Errorf("PseudoLocale = %q", got)
	}
}

func TestValidateStringTableRefusesUnknownPlaceholderStyle(t *testing.T) {
	badTables := []struct {
		name    string
		yaml    string
		wantSub string
	}{
		{
			name:    "unknown style in string",
			yaml:    "version: 1\nlocale: en\nstrings:\n  hud.gold: 'Gold: {gold, currency}'\n",
			wantSub: `unknown style "currency"`,
		},
		{
			name:    "unknown style in plural",
			yaml:    "version: 1\nlocale: en\nplurals:\n  coins:\n    other: '{count, bogus} coins'\n",
			wantSub: `unknown style "bogus"`,
		},
		{
			name:    "invalid percent decimals",
			yaml:    "version: 1\nlocale: en\nstrings:\n  off: '{off, percent, -1}'\n",
			wantSub: "invalid percent option",
		},
		{
			name:    "negative zero decimals rejected",
			yaml:    "version: 1\nlocale: en\nstrings:\n  off: '{off, number, -0}'\n",
			wantSub: "invalid number option",
		},
		{
			name:    "plus sign decimals rejected",
			yaml:    "version: 1\nlocale: en\nstrings:\n  off: '{off, number, +2}'\n",
			wantSub: "invalid number option",
		},
		{
			name:    "invalid list option",
			yaml:    "version: 1\nlocale: en\nstrings:\n  who: '{names, list, xor}'\n",
			wantSub: "invalid list option",
		},
		{
			name:    "empty option after comma",
			yaml:    "version: 1\nlocale: en\nstrings:\n  gold: '{gold, number, }'\n",
			wantSub: "empty style option",
		},
		{
			name:    "too many comma parts",
			yaml:    "version: 1\nlocale: en\nstrings:\n  gold: '{gold, number, 2, latin}'\n",
			wantSub: "too many comma-separated parts",
		},
	}
	for _, tc := range badTables {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseYAML([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("ParseYAML accepted %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestCheckPlaceholderStyles(t *testing.T) {
	en := &StringTable{
		Version: StringTableVersion,
		Locale:  "en",
		Strings: map[string]string{
			"hud.gold":   "Gold: {gold, number}",
			"hud.crit":   "Crit {chance, percent, 0}",
			"hud.static": "Hello",
		},
		Plurals: map[string]PluralForms{
			"coins": {One: "{count, number} coin", Other: "{count, number} coins"},
		},
	}
	de := &StringTable{
		Version: StringTableVersion,
		Locale:  "de",
		Strings: map[string]string{
			"hud.gold": "Gold: {gold, percent}", // mismatch: percent vs number
			"hud.crit": "Krit {chance, percent, 1}",
		},
		Plurals: map[string]PluralForms{
			"coins": {One: "{count} Münze", Other: "{count, number} Münzen"}, // mismatch: plain vs number
		},
	}
	ar := &StringTable{
		Version: StringTableVersion,
		Locale:  "ar",
		Strings: map[string]string{
			"hud.gold": "الذهب: {gold, number, latin}", // same style ("number"), latin option allowed
		},
	}

	got := CheckPlaceholderStyles(en, de, ar)
	if len(got) != 2 {
		t.Fatalf("CheckPlaceholderStyles returned %d mismatches, want 2: %+v", len(got), got)
	}
	if got[0].Locale != "de" || got[0].Key != "coins" || !got[0].IsPlural || got[0].PluralCategory != PluralOne || got[0].Style != "" || got[0].BaseStyle != "number" {
		t.Errorf("mismatch[0] = %+v", got[0])
	}
	if got[1].Locale != "de" || got[1].Key != "hud.gold" || got[1].IsPlural || got[1].Style != "percent" || got[1].BaseStyle != "number" {
		t.Errorf("mismatch[1] = %+v", got[1])
	}

	// BaseLocale reflects the locale that actually introduced the placeholder.
	en2 := &StringTable{Version: StringTableVersion, Locale: "en", Strings: map[string]string{"note": "Hello"}}
	de2 := &StringTable{Version: StringTableVersion, Locale: "de", Strings: map[string]string{"note": "Bonus: {bonus, number}"}}
	fr2 := &StringTable{Version: StringTableVersion, Locale: "fr", Strings: map[string]string{"note": "Bonus: {bonus, percent}"}}
	got2 := CheckPlaceholderStyles(en2, de2, fr2)
	if len(got2) != 1 || got2[0].BaseLocale != "de" || got2[0].Locale != "fr" || got2[0].BaseStyle != "number" || got2[0].Style != "percent" {
		t.Errorf("CheckPlaceholderStyles base attribution = %+v", got2)
	}
}
