// Command cldrformat generates compact decimal, list, and short duration
// formatting tables for github.com/nsgo-dev/game/pkg/l10n from pinned
// Unicode CLDR 48.2 common/main/*.xml files.
//
// Run from tools/:
//
//	go run ./cldrformat
//	go run ./cldrformat -dir /path/to/cldr/common/main
//	go run ./cldrformat -check
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	cldrVersion = "48.2"
	cldrBaseURL = "https://raw.githubusercontent.com/unicode-org/cldr/release-48-2/common/main/"
)

type localeSource struct {
	file   string // CLDR XML basename without .xml (e.g. "zh_Hant")
	tag    string // Normalized BCP-47 tag (e.g. "zh-Hant")
	parent string // Parent tag for CLDR inheritance ("", "root", or "zh")
	sha256 string
}

var cldrSources = []localeSource{
	{"root", "root", "", "f69ab139130793ab721b6d1be8c1385b9a051e0b7c5893615533bcfa7bab0448"},
	{"ar", "ar", "root", "94b2fea65038e61fa34b9b3efd728ab55e12c77644e61d283e63464ff57e13b7"},
	{"de", "de", "root", "15dbc0a59d188b243b9bd781ae245267f700ec8cd1b1d93ed760e5dd1b3cc1c6"},
	{"en", "en", "root", "67607f4c9cf57157e70564987d8ae92a9ddcd73c00a2f1cd6abf79524a969cbd"},
	{"es", "es", "root", "727d29597d9e0e4f7a1951ebb26aca2f063f89d07190c933ee56451c01334d27"},
	{"fr", "fr", "root", "ebc67e303a56940609c892ededb3697e3b291466cf9622dd2c389ad48872e98f"},
	{"hi", "hi", "root", "5fa900f98f3f4ca70f73af23925783f73c62856d84892be9f364e05f4f10b261"},
	{"id", "id", "root", "361f434ecedb64caba5ab9be046d51540673f890a8d7b0c6a4ba8f9a960f21e5"},
	{"it", "it", "root", "cf1e21c333efa6b61c769be824f8a410503f210f60ee157fa40ed12950dcd632"},
	{"ja", "ja", "root", "24bc2347a4fc2d1d331f122f5f4c4f05ce435513f4f5280b16a428aad8753fdc"},
	{"ko", "ko", "root", "d2f0deacc2773eb4f5d9b6afc0f853a5dcd96ca1f0d26341a65c717407edde56"},
	{"nl", "nl", "root", "34f1b135e0d5a27a8059c9a4183b54fc548e2b14a8211437d9717fff719203d0"},
	{"pl", "pl", "root", "57ebc68f595f449b56ca2a046a3045ff86f16194a45fc0c105e8fa5cae0fc66c"},
	{"pt", "pt", "root", "8e8bf8174c5b9138f32f6851a337877d175ca171e1a664f758f27f5d12e68b4f"},
	{"ru", "ru", "root", "a90f5d3e76d18e00ee430c369809a1e19f3a1bdf32f86abc0cb3a5f416de18fb"},
	{"th", "th", "root", "01cfee1630fc9c0cdc8196ac8632d173493694e18e2ae9e061b945ecd91809ed"},
	{"tr", "tr", "root", "97a18c0727e1e34c297b3fc08ce5d1470ef1b87558fc0e81bdee3336d0241910"},
	{"uk", "uk", "root", "e1f8b87b56985273082d496cbcf783c9085af854a8c0ed28d698b48e08d7b443"},
	{"vi", "vi", "root", "750db13b9bd918fd30216a7508ef3635a12984354454430cdaa4ce419005e66f"},
	{"zh", "zh", "root", "b1ef8bcadcf19fa8914d9ba812a7bcec124c72fecbf4acea02e4c8bd2fe51866"},
	{"zh_Hant", "zh-Hant", "zh", "3af22c10d26b47fec92cbb1aeab62e057a45caf8760860dbbe6fdb548a24bc64"},
}

const inheritMarker = "↑↑↑"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "cldrformat: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, _ io.Writer) error {
	fs := flag.NewFlagSet("cldrformat", flag.ContinueOnError)
	inDir := fs.String("dir", "", "directory containing CLDR common/main/*.xml files (default: fetch pinned CLDR "+cldrVersion+")")
	outDir := fs.String("out", "", "output directory for generated files (default: <repo>/pkg/l10n)")
	check := fs.Bool("check", false, "verify committed generated file matches without rewriting")
	verifyHash := fs.Bool("verify-hash", true, "verify SHA-256 of each XML file against pinned CLDR "+cldrVersion)
	if err := fs.Parse(args); err != nil {
		return err
	}

	dir := *outDir
	if dir == "" {
		repoRoot, err := findRepoRoot()
		if err != nil {
			return err
		}
		dir = filepath.Join(repoRoot, "pkg", "l10n")
	}

	rawDocs := make(map[string]*ldmlDoc, len(cldrSources))
	for _, src := range cldrSources {
		data, err := readSource(*inDir, src, *verifyHash)
		if err != nil {
			return err
		}
		var doc ldmlDoc
		if err := xml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("parse %s.xml: %w", src.file, err)
		}
		rawDocs[src.tag] = &doc
	}

	resolved, err := resolveAll(rawDocs)
	if err != nil {
		return err
	}

	code, err := generateCode(resolved)
	if err != nil {
		return err
	}

	outPath := filepath.Join(dir, "format_cldr_gen.go")
	if *check {
		existing, err := os.ReadFile(outPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", outPath, err)
		}
		if !bytes.Equal(existing, code) {
			return fmt.Errorf("%s is out of date; run (cd tools && go run ./cldrformat)", outPath)
		}
		fmt.Fprintf(stdout, "cldrformat: generated file in %s matches CLDR %s\n", dir, cldrVersion)
		return nil
	}

	if err := os.WriteFile(outPath, code, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	fmt.Fprintf(stdout, "cldrformat: wrote %s for CLDR %s\n", outPath, cldrVersion)
	return nil
}

func findRepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "pkg", "l10n", "plural.go")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find repository root containing pkg/l10n/plural.go")
		}
	}
}

func readSource(inDir string, src localeSource, verify bool) ([]byte, error) {
	var data []byte
	var err error
	if inDir != "" {
		data, err = os.ReadFile(filepath.Join(inDir, src.file+".xml"))
		if err != nil {
			return nil, fmt.Errorf("read %s.xml: %w", src.file, err)
		}
	} else {
		resp, err := http.Get(cldrBaseURL + src.file + ".xml")
		if err != nil {
			return nil, fmt.Errorf("fetch %s.xml: %w", src.file, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fetch %s.xml: HTTP %s", src.file, resp.Status)
		}
		data, err = io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read %s.xml response: %w", src.file, err)
		}
	}
	if verify {
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		if got != src.sha256 {
			return nil, fmt.Errorf("%s.xml SHA-256 = %s, want %s", src.file, got, src.sha256)
		}
	}
	return data, nil
}

// LDML XML structures (subset needed for compact decimals, lists, and duration units).

type ldmlDoc struct {
	Numbers      ldmlNumbers      `xml:"numbers"`
	ListPatterns ldmlListPatterns `xml:"listPatterns"`
	Units        ldmlUnits        `xml:"units"`
}

type ldmlNumbers struct {
	DecimalFormats []ldmlDecimalFormats `xml:"decimalFormats"`
}

type ldmlDecimalFormats struct {
	NumberSystem string                    `xml:"numberSystem,attr"`
	Lengths      []ldmlDecimalFormatLength `xml:"decimalFormatLength"`
}

type ldmlDecimalFormatLength struct {
	Type    string              `xml:"type,attr"`
	Formats []ldmlDecimalFormat `xml:"decimalFormat"`
}

type ldmlDecimalFormat struct {
	Patterns []ldmlCompactPattern `xml:"pattern"`
}

type ldmlCompactPattern struct {
	Type  string `xml:"type,attr"`
	Count string `xml:"count,attr"`
	Alt   string `xml:"alt,attr"`
	Text  string `xml:",chardata"`
}

type ldmlListPatterns struct {
	Patterns []ldmlListPattern `xml:"listPattern"`
}

type ldmlListPattern struct {
	Type  string                `xml:"type,attr"`
	Parts []ldmlListPatternPart `xml:"listPatternPart"`
}

type ldmlListPatternPart struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type ldmlUnits struct {
	Lengths []ldmlUnitLength `xml:"unitLength"`
}

type ldmlUnitLength struct {
	Type  string     `xml:"type,attr"`
	Units []ldmlUnit `xml:"unit"`
}

type ldmlUnit struct {
	Type     string            `xml:"type,attr"`
	Patterns []ldmlUnitPattern `xml:"unitPattern"`
}

type ldmlUnitPattern struct {
	Count string `xml:"count,attr"`
	Case  string `xml:"case,attr"`
	Alt   string `xml:"alt,attr"`
	Text  string `xml:",chardata"`
}

// Resolved structures.

type listPattern struct {
	Start  string
	Middle string
	End    string
	Two    string
}

type pluralTemplates struct {
	Zero  string
	One   string
	Two   string
	Few   string
	Many  string
	Other string
}

type compactAffix struct {
	Prefix string
	Suffix string
}

type compactEntry struct {
	Divisor float64 // 0 means do not compact (fall back to plain grouping)
	Forms   map[string]compactAffix
}

type durationData struct {
	Day    pluralTemplates
	Hour   pluralTemplates
	Minute pluralTemplates
	Second pluralTemplates
	Join   listPattern
}

type localeData struct {
	Tag      string
	Compact  [12]compactEntry // powers 10^3 .. 10^14
	ListAnd  listPattern
	ListOr   listPattern
	Duration durationData
}

func resolveAll(docs map[string]*ldmlDoc) ([]localeData, error) {
	// Resolve in source order (root first, then zh before zh-Hant).
	byTag := make(map[string]*localeData, len(cldrSources))
	out := make([]localeData, 0, len(cldrSources))

	for _, src := range cldrSources {
		doc := docs[src.tag]
		var parent *localeData
		if src.parent != "" {
			parent = byTag[src.parent]
		}

		ld := localeData{Tag: src.tag}
		// Compact short decimals (skip inheritance from root so unlisted magnitudes/locales don't use root's 0G).
		var compactParent *localeData
		if src.parent != "" && src.parent != "root" {
			compactParent = parent
		}
		var err error
		ld.Compact, err = resolveCompact(doc, compactParent)
		if err != nil {
			return nil, fmt.Errorf("%s compact: %w", src.tag, err)
		}

		// List patterns (inherit from parent -> root).
		var pAnd, pOr listPattern
		if parent != nil {
			pAnd, pOr = parent.ListAnd, parent.ListOr
		}
		ld.ListAnd = resolveListPattern(doc, "standard", pAnd)
		ld.ListOr = resolveListPattern(doc, "or", pOr)

		// Duration units (narrow with inheritance to short -> parent -> root).
		var pDur *durationData
		if parent != nil {
			pDur = &parent.Duration
		}
		ld.Duration = resolveDuration(src.tag, doc, pDur)

		cp := ld
		byTag[src.tag] = &cp
		out = append(out, ld)
	}
	return out, nil
}

func resolveCompact(doc *ldmlDoc, parent *localeData) ([12]compactEntry, error) {
	var out [12]compactEntry
	if parent != nil {
		for i := range out {
			out[i] = compactEntry{
				Divisor: parent.Compact[i].Divisor,
				Forms:   cloneAffixMap(parent.Compact[i].Forms),
			}
		}
	}

	// Find short decimalFormatLength for latn (or default empty numberSystem).
	var patterns []ldmlCompactPattern
	for _, df := range doc.Numbers.DecimalFormats {
		if df.NumberSystem != "" && df.NumberSystem != "latn" {
			continue
		}
		for _, dfl := range df.Lengths {
			if dfl.Type != "short" {
				continue
			}
			for _, f := range dfl.Formats {
				patterns = append(patterns, f.Patterns...)
			}
		}
	}

	byExp := make(map[int]map[string]string)
	for _, p := range patterns {
		if p.Alt != "" {
			continue
		}
		exp, ok := powerOfTen(p.Type)
		if !ok || exp < 3 || exp > 14 {
			continue
		}
		count := p.Count
		if count == "" {
			count = "other"
		}
		if byExp[exp] == nil {
			byExp[exp] = make(map[string]string)
		}
		byExp[exp][count] = p.Text
	}

	for exp := 3; exp <= 14; exp++ {
		idx := exp - 3
		m := byExp[exp]
		if len(m) == 0 {
			continue
		}
		otherRaw := m["other"]
		if otherRaw == "" || otherRaw == inheritMarker {
			continue
		}
		divisor, otherAffix, err := parseCompactPattern(exp, otherRaw)
		if err != nil {
			return out, fmt.Errorf("10^%d other %q: %w", exp, otherRaw, err)
		}
		entry := compactEntry{
			Divisor: divisor,
			Forms:   map[string]compactAffix{"other": otherAffix},
		}
		if divisor > 0 {
			for _, cat := range []string{"zero", "one", "two", "few", "many"} {
				raw := m[cat]
				if raw == "" || raw == inheritMarker {
					continue
				}
				d2, affix, err := parseCompactPattern(exp, raw)
				if err != nil {
					return out, fmt.Errorf("10^%d %s %q: %w", exp, cat, raw, err)
				}
				if d2 == divisor && affix != otherAffix {
					entry.Forms[cat] = affix
				}
			}
		}
		out[idx] = entry
	}
	return out, nil
}

func cloneAffixMap(in map[string]compactAffix) map[string]compactAffix {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]compactAffix, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func powerOfTen(s string) (int, bool) {
	if len(s) < 2 || s[0] != '1' {
		return 0, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != '0' {
			return 0, false
		}
	}
	return len(s) - 1, true
}

// parseCompactPattern parses a CLDR compact pattern such as "0K", "00\u00a0k", "0\u00a0Mio'.'", or "0".
func parseCompactPattern(exp int, raw string) (float64, compactAffix, error) {
	// Positive subpattern only (split on unquoted ';').
	var prefix, suffix strings.Builder
	zeros := 0
	seenZero := false
	inQuote := false
	for i := 0; i < len(raw); {
		if raw[i] == '\'' {
			if i+1 < len(raw) && raw[i+1] == '\'' {
				if !seenZero {
					prefix.WriteByte('\'')
				} else {
					suffix.WriteByte('\'')
				}
				i += 2
				continue
			}
			inQuote = !inQuote
			i++
			continue
		}
		if !inQuote && raw[i] == ';' {
			break
		}
		if !inQuote && raw[i] == '0' {
			seenZero = true
			zeros++
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(raw[i:])
		if !seenZero {
			prefix.WriteRune(r)
		} else {
			suffix.WriteRune(r)
		}
		i += size
	}
	if zeros == 0 {
		return 0, compactAffix{}, fmt.Errorf("compact pattern has no 0 placeholder")
	}
	affix := compactAffix{Prefix: prefix.String(), Suffix: suffix.String()}
	if affix.Prefix == "" && affix.Suffix == "" {
		return 0, compactAffix{}, nil
	}
	divExp := exp - (zeros - 1)
	if divExp < 0 {
		return 0, compactAffix{}, fmt.Errorf("invalid divisor exponent %d", divExp)
	}
	return math.Pow10(divExp), affix, nil
}

func resolveListPattern(doc *ldmlDoc, wantType string, fallback listPattern) listPattern {
	out := fallback
	for _, lp := range doc.ListPatterns.Patterns {
		t := lp.Type
		if t == "" {
			t = "standard"
		}
		if t != wantType {
			continue
		}
		for _, part := range lp.Parts {
			if part.Text == "" || part.Text == inheritMarker {
				continue
			}
			switch part.Type {
			case "start":
				out.Start = part.Text
			case "middle":
				out.Middle = part.Text
			case "end":
				out.End = part.Text
			case "2":
				out.Two = part.Text
			}
		}
	}
	return out
}

func resolveDuration(tag string, doc *ldmlDoc, parent *durationData) durationData {
	var out durationData
	if parent != nil {
		out = *parent
	}

	shortUnits := extractUnits(doc, "short")
	narrowUnits := extractUnits(doc, "narrow")

	pickUnit := func(unitName string, fallback pluralTemplates) pluralTemplates {
		shortT := resolvePluralTemplates(shortUnits[unitName], fallback)
		narrowRaw := narrowUnits[unitName]
		// For Japanese, CLDR's "narrow" duration units fall back to ASCII ("{0}d", "{0}h", "{0}m", "{0}s")
		// while "short" carries the kanji units ("{0} 日", "{0} 時間", "{0} 分", "{0} 秒") and unit-narrow
		// joins without spaces ("{0}{1}"). Strip the space between {0} and the kanji so 95s formats as "1分35秒".
		if tag == "ja" {
			return stripPlaceholderSpace(shortT)
		}
		return resolvePluralTemplates(narrowRaw, shortT)
	}

	out.Day = pickUnit("duration-day", out.Day)
	out.Hour = pickUnit("duration-hour", out.Hour)
	out.Minute = pickUnit("duration-minute", out.Minute)
	out.Second = pickUnit("duration-second", out.Second)

	// Join pattern: start from parent or CLDR narrow default "{0} {1}".
	join := listPattern{Start: "{0} {1}", Middle: "{0} {1}", End: "{0} {1}", Two: "{0} {1}"}
	if parent != nil && parent.Join.Start != "" {
		join = parent.Join
	}
	if hasAnyListPattern(doc, "unit-narrow") {
		rawNarrow := resolveListPattern(doc, "unit-narrow", listPattern{})
		if rawNarrow.Start != "" {
			join.Start = rawNarrow.Start
		}
		if rawNarrow.Middle != "" {
			join.Middle = rawNarrow.Middle
		}
		if rawNarrow.End != "" {
			join.End = rawNarrow.End
		}
		if rawNarrow.Two != "" {
			join.Two = rawNarrow.Two
		} else if rawNarrow.End != "" {
			join.Two = rawNarrow.End
		}
	} else if hasAnyListPattern(doc, "unit-short") {
		rawShort := resolveListPattern(doc, "unit-short", listPattern{})
		if rawShort.Start != "" && rawShort.Start == rawShort.Middle && rawShort.Start == rawShort.End && (rawShort.Two == "" || rawShort.Two == rawShort.Start) {
			join = listPattern{Start: rawShort.Start, Middle: rawShort.Start, End: rawShort.Start, Two: rawShort.Start}
		}
	}
	out.Join = join
	return out
}

func hasAnyListPattern(doc *ldmlDoc, wantType string) bool {
	for _, lp := range doc.ListPatterns.Patterns {
		if lp.Type == wantType {
			for _, p := range lp.Parts {
				if p.Text != "" && p.Text != inheritMarker {
					return true
				}
			}
		}
	}
	return false
}

func extractUnits(doc *ldmlDoc, length string) map[string]map[string]string {
	out := make(map[string]map[string]string)
	for _, ul := range doc.Units.Lengths {
		if ul.Type != length {
			continue
		}
		for _, u := range ul.Units {
			switch u.Type {
			case "duration-day", "duration-hour", "duration-minute", "duration-second":
				m := make(map[string]string)
				for _, p := range u.Patterns {
					if p.Case != "" || p.Alt != "" {
						continue
					}
					c := p.Count
					if c == "" {
						c = "other"
					}
					m[c] = p.Text
				}
				out[u.Type] = m
			}
		}
	}
	return out
}

func resolvePluralTemplates(raw map[string]string, fallback pluralTemplates) pluralTemplates {
	out := fallback
	if len(raw) == 0 {
		return out
	}
	other := raw["other"]
	if other != "" && other != inheritMarker {
		out = pluralTemplates{Other: other}
	}
	set := func(dst *string, cat string) {
		v := raw[cat]
		if v == "" || v == inheritMarker {
			if other != "" && other != inheritMarker {
				*dst = ""
			}
			return
		}
		if v != out.Other {
			*dst = v
		} else {
			*dst = ""
		}
	}
	set(&out.Zero, "zero")
	set(&out.One, "one")
	set(&out.Two, "two")
	set(&out.Few, "few")
	set(&out.Many, "many")
	return out
}

func stripPlaceholderSpace(p pluralTemplates) pluralTemplates {
	clean := func(s string) string {
		return strings.ReplaceAll(s, "{0} ", "{0}")
	}
	return pluralTemplates{
		Zero:  clean(p.Zero),
		One:   clean(p.One),
		Two:   clean(p.Two),
		Few:   clean(p.Few),
		Many:  clean(p.Many),
		Other: clean(p.Other),
	}
}

func generateCode(locales []localeData) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by tools/cldrformat from Unicode CLDR %s (common/main/*.xml); DO NOT EDIT.\n\n", cldrVersion)
	b.WriteString("package l10n\n\n")

	b.WriteString("type cldrListPattern struct {\n")
	b.WriteString("\tstart, middle, end, two string\n")
	b.WriteString("}\n\n")

	b.WriteString("type cldrCompactAffix struct {\n")
	b.WriteString("\tprefix, suffix string\n")
	b.WriteString("}\n\n")

	b.WriteString("type cldrCompactScale struct {\n")
	b.WriteString("\tdivisor float64\n")
	b.WriteString("\tother   cldrCompactAffix\n")
	b.WriteString("\tforms   map[PluralCategory]cldrCompactAffix\n")
	b.WriteString("}\n\n")

	b.WriteString("type cldrDurationRules struct {\n")
	b.WriteString("\tday, hour, minute, second PluralForms\n")
	b.WriteString("\tjoin                      cldrListPattern\n")
	b.WriteString("}\n\n")

	// Emit root list & duration fallbacks.
	var rootData localeData
	for _, ld := range locales {
		if ld.Tag == "root" {
			rootData = ld
			break
		}
	}
	fmt.Fprintf(&b, "var cldrRootListAnd = %s\n", formatListPatternLiteral(rootData.ListAnd))
	fmt.Fprintf(&b, "var cldrRootListOr = %s\n", formatListPatternLiteral(rootData.ListOr))
	fmt.Fprintf(&b, "var cldrRootDuration = %s\n\n", formatDurationLiteral(rootData.Duration))

	// Emit compact rules map (excluding root so unlisted locales fall back to plain grouping).
	b.WriteString("var cldrCompactRules = map[string][12]cldrCompactScale{\n")
	for _, ld := range locales {
		if ld.Tag == "root" {
			continue
		}
		fmt.Fprintf(&b, "\t%s: {\n", strconv.Quote(ld.Tag))
		for i, e := range ld.Compact {
			if e.Divisor == 0 {
				b.WriteString("\t\t{},\n")
				continue
			}
			other := e.Forms["other"]
			fmt.Fprintf(&b, "\t\t{divisor: 1e%d, other: %s", int(math.Round(math.Log10(e.Divisor))), formatAffixLiteral(other))
			if len(e.Forms) > 1 {
				b.WriteString(", forms: map[PluralCategory]cldrCompactAffix{")
				for _, cat := range []struct {
					name string
					goID string
				}{
					{"zero", "PluralZero"},
					{"one", "PluralOne"},
					{"two", "PluralTwo"},
					{"few", "PluralFew"},
					{"many", "PluralMany"},
				} {
					if af, ok := e.Forms[cat.name]; ok {
						fmt.Fprintf(&b, "%s: %s, ", cat.goID, formatAffixBody(af))
					}
				}
				b.WriteString("}")
			}
			fmt.Fprintf(&b, "}, // 1e%d\n", i+3)
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("}\n\n")

	// Emit list patterns maps.
	b.WriteString("var cldrListAndRules = map[string]cldrListPattern{\n")
	for _, ld := range locales {
		if ld.Tag == "root" {
			continue
		}
		fmt.Fprintf(&b, "\t%s: %s,\n", strconv.Quote(ld.Tag), formatListPatternBody(ld.ListAnd))
	}
	b.WriteString("}\n\n")

	b.WriteString("var cldrListOrRules = map[string]cldrListPattern{\n")
	for _, ld := range locales {
		if ld.Tag == "root" {
			continue
		}
		fmt.Fprintf(&b, "\t%s: %s,\n", strconv.Quote(ld.Tag), formatListPatternBody(ld.ListOr))
	}
	b.WriteString("}\n\n")

	// Emit duration rules map.
	b.WriteString("var cldrDurationLocaleRules = map[string]cldrDurationRules{\n")
	for _, ld := range locales {
		if ld.Tag == "root" {
			continue
		}
		fmt.Fprintf(&b, "\t%s: %s,\n", strconv.Quote(ld.Tag), formatDurationBody(ld.Duration))
	}
	b.WriteString("}\n")

	formatted, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("gofmt generated code: %w\n%s", err, b.String())
	}
	return formatted, nil
}

func formatAffixBody(a compactAffix) string {
	var parts []string
	if a.Prefix != "" {
		parts = append(parts, "prefix: "+strconv.Quote(a.Prefix))
	}
	if a.Suffix != "" {
		parts = append(parts, "suffix: "+strconv.Quote(a.Suffix))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func formatAffixLiteral(a compactAffix) string {
	return "cldrCompactAffix" + formatAffixBody(a)
}

func formatListPatternBody(lp listPattern) string {
	return fmt.Sprintf("{start: %s, middle: %s, end: %s, two: %s}",
		strconv.Quote(lp.Start), strconv.Quote(lp.Middle), strconv.Quote(lp.End), strconv.Quote(lp.Two))
}

func formatListPatternLiteral(lp listPattern) string {
	return "cldrListPattern" + formatListPatternBody(lp)
}

func formatPluralFormsLiteral(p pluralTemplates) string {
	var parts []string
	if p.Zero != "" {
		parts = append(parts, "Zero: "+strconv.Quote(p.Zero))
	}
	if p.One != "" {
		parts = append(parts, "One: "+strconv.Quote(p.One))
	}
	if p.Two != "" {
		parts = append(parts, "Two: "+strconv.Quote(p.Two))
	}
	if p.Few != "" {
		parts = append(parts, "Few: "+strconv.Quote(p.Few))
	}
	if p.Many != "" {
		parts = append(parts, "Many: "+strconv.Quote(p.Many))
	}
	if p.Other != "" {
		parts = append(parts, "Other: "+strconv.Quote(p.Other))
	}
	return "PluralForms{" + strings.Join(parts, ", ") + "}"
}

func formatDurationBody(d durationData) string {
	return fmt.Sprintf("{\n\t\tday: %s,\n\t\thour: %s,\n\t\tminute: %s,\n\t\tsecond: %s,\n\t\tjoin: %s,\n\t}",
		formatPluralFormsLiteral(d.Day),
		formatPluralFormsLiteral(d.Hour),
		formatPluralFormsLiteral(d.Minute),
		formatPluralFormsLiteral(d.Second),
		formatListPatternLiteral(d.Join))
}

func formatDurationLiteral(d durationData) string {
	return "cldrDurationRules" + formatDurationBody(d)
}
