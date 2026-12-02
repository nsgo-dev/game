package l10n

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// POOptions configures ExportPO and ExportPOT.
type POOptions struct {
	// Project is written to the Project-Id-Version header (defaults to "nsgo-game").
	Project string
	// Comments maps message keys to translator notes emitted as "#." extracted comments.
	Comments map[string]string
	// References maps message keys to source locations ("file:line") emitted as "#:" comments.
	References map[string][]string
	// PluralKeys optionally marks extra keys passed to ExportPOT as plural entries when
	// they do not exist in the source StringTable yet.
	PluralKeys map[string]bool
}

// POImportResult holds the decoded StringTable and metadata from ImportPO.
type POImportResult struct {
	// Locale is the normalized BCP-47 locale tag resolved from the locale parameter
	// or the PO file's Language header.
	Locale string
	// Table holds every non-empty, non-fuzzy translated string and plural entry.
	Table *StringTable
	// Comments maps message keys to translator notes ("#." / "# ") found in the PO file.
	Comments map[string]string
	// Fuzzy lists sorted message keys marked with "#, fuzzy" in the PO file; fuzzy
	// translations are not merged into Table so unreviewed guesses are never imported silently.
	Fuzzy []string
}

const poPluralFormTag = "nsgo-plural-form:"

// gettextPluralFormsHeader returns the GNU gettext Plural-Forms header value
// matching evalCLDRPluralRule and PluralCategories for locale.
func gettextPluralFormsHeader(locale string) string {
	id := pluralRuleID(locale)
	if int(id) < len(cldrGettextPluralForms) {
		return cldrGettextPluralForms[id]
	}
	return cldrGettextPluralForms[0]
}

// cldrGettextPluralForms maps each of the 30 CLDR integer cardinal rule IDs in
// plurals_cldr_gen.go to its exact GNU gettext Plural-Forms expression, whose
// output index 0..nplurals-1 corresponds to PluralCategories(locale) in canonical
// CLDR order (zero, one, two, few, many, other).
var cldrGettextPluralForms = [30]string{
	// 0: [other] (ja, zh, ko, vi, th, root, ...)
	0: "nplurals=1; plural=0;",
	// 1: [one, other] (en, de, nl, sv, ...)
	1: "nplurals=2; plural=(n != 1);",
	// 2: [one, other] (ak, hy, ln, mg, pa, si, ...)
	2: "nplurals=2; plural=(n > 1);",
	// 3: [one, other] (am, bn, fa, gu, hi, kn, zu, ...)
	3: "nplurals=2; plural=(n != 0 && n != 1);",
	// 4: [zero, one, two, few, many, other] (ar, ars)
	4: "nplurals=6; plural=(n == 0 ? 0 : n == 1 ? 1 : n == 2 ? 2 : n%100 >= 3 && n%100 <= 10 ? 3 : n%100 >= 11 && n%100 <= 99 ? 4 : 5);",
	// 5: [one, few, many] (be, ru, uk)
	5: "nplurals=3; plural=(n%10 == 1 && n%100 != 11 ? 0 : n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14) ? 1 : 2);",
	// 6: [zero, one, other] (blo, cv, ksh)
	6: "nplurals=3; plural=(n == 0 ? 0 : n == 1 ? 1 : 2);",
	// 7: [one, two, few, many, other] (br)
	7: "nplurals=5; plural=(n%10 == 1 && n%100 != 11 && n%100 != 71 && n%100 != 91 ? 0 : n%10 == 2 && n%100 != 12 && n%100 != 72 && n%100 != 92 ? 1 : ((n%10 >= 3 && n%10 <= 4) || n%10 == 9) && (n%100 < 10 || n%100 > 19) && (n%100 < 70 || n%100 > 79) && (n%100 < 90 || n%100 > 99) ? 2 : n != 0 && n%1000000 == 0 ? 3 : 4);",
	// 8: [one, few, other] (bs, hr, sh, sr)
	8: "nplurals=3; plural=(n%10 == 1 && n%100 != 11 ? 0 : n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14) ? 1 : 2);",
	// 9: [one, many, other] (ca, es, it, lld, pt-PT, scn, vec)
	9: "nplurals=3; plural=(n == 1 ? 0 : n != 0 && n%1000000 == 0 ? 1 : 2);",
	// 10: [one, other] (ceb, fil, tl)
	10: "nplurals=2; plural=((n >= 1 && n <= 3) || (n%10 != 4 && n%10 != 6 && n%10 != 9) ? 0 : 1);",
	// 11: [one, few, other] (cs, sk)
	11: "nplurals=3; plural=(n == 1 ? 0 : n >= 2 && n <= 4 ? 1 : 2);",
	// 12: [zero, one, two, few, many, other] (cy)
	12: "nplurals=6; plural=(n == 0 ? 0 : n == 1 ? 1 : n == 2 ? 2 : n == 3 ? 3 : n == 6 ? 4 : 5);",
	// 13: [one, two, few, other] (dsb, hsb, sl)
	13: "nplurals=4; plural=(n%100 == 1 ? 0 : n%100 == 2 ? 1 : n%100 >= 3 && n%100 <= 4 ? 2 : 3);",
	// 14: [one, many, other] (fr, pt)
	14: "nplurals=3; plural=(n <= 1 ? 0 : n != 0 && n%1000000 == 0 ? 1 : 2);",
	// 15: [one, two, few, many, other] (ga)
	15: "nplurals=5; plural=(n == 1 ? 0 : n == 2 ? 1 : n >= 3 && n <= 6 ? 2 : n >= 7 && n <= 10 ? 3 : 4);",
	// 16: [one, two, few, other] (gd)
	16: "nplurals=4; plural=(n == 1 || n == 11 ? 0 : n == 2 || n == 12 ? 1 : (n >= 3 && n <= 10) || (n >= 13 && n <= 19) ? 2 : 3);",
	// 17: [one, two, few, other] (gv)
	17: "nplurals=4; plural=(n%10 == 1 ? 0 : n%10 == 2 ? 1 : n%100 == 0 || n%100 == 20 || n%100 == 40 || n%100 == 60 || n%100 == 80 ? 2 : 3);",
	// 18: [one, two, other] (he, iu, iw, naq, sat, se, sma, smi, smj, smn, sms)
	18: "nplurals=3; plural=(n == 1 ? 0 : n == 2 ? 1 : 2);",
	// 19: [one, other] (is, mk)
	19: "nplurals=2; plural=(n%10 == 1 && n%100 != 11 ? 0 : 1);",
	// 20: [zero, one, two, few, many, other] (kw)
	20: "nplurals=6; plural=(n == 0 ? 0 : n == 1 ? 1 : (n%100 == 2 || n%100 == 22 || n%100 == 42 || n%100 == 62 || n%100 == 82) || (n%1000 == 0 && ((n%100000 >= 1000 && n%100000 <= 20000) || n%100000 == 40000 || n%100000 == 60000 || n%100000 == 80000)) || (n != 0 && n%1000000 == 100000) ? 2 : (n%100 == 3 || n%100 == 23 || n%100 == 43 || n%100 == 63 || n%100 == 83) ? 3 : n != 1 && (n%100 == 1 || n%100 == 21 || n%100 == 41 || n%100 == 61 || n%100 == 81) ? 4 : 5);",
	// 21: [zero, one, other] (lag)
	21: "nplurals=3; plural=(n == 0 ? 0 : n == 1 ? 1 : 2);",
	// 22: [one, few, other] (lt)
	22: "nplurals=3; plural=(n%10 == 1 && (n%100 < 11 || n%100 > 19) ? 0 : n%10 >= 2 && n%10 <= 9 && (n%100 < 11 || n%100 > 19) ? 1 : 2);",
	// 23: [zero, one, other] (lv, prg)
	23: "nplurals=3; plural=(n%10 == 0 || (n%100 >= 11 && n%100 <= 19) ? 0 : n%10 == 1 && n%100 != 11 ? 1 : 2);",
	// 24: [one, few, other] (mo, ro)
	24: "nplurals=3; plural=(n == 1 ? 0 : n == 0 || (n != 1 && n%100 >= 1 && n%100 <= 19) ? 1 : 2);",
	// 25: [one, two, few, many, other] (mt)
	25: "nplurals=5; plural=(n == 1 ? 0 : n == 2 ? 1 : n == 0 || (n%100 >= 3 && n%100 <= 10) ? 2 : n%100 >= 11 && n%100 <= 19 ? 3 : 4);",
	// 26: [one, few, many] (pl)
	26: "nplurals=3; plural=(n == 1 ? 0 : n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14) ? 1 : 2);",
	// 27: [one, two, few, other] (sgs)
	27: "nplurals=4; plural=(n%10 == 1 && n%100 != 11 ? 0 : n == 2 ? 1 : n != 2 && n%10 >= 2 && n%10 <= 9 && (n%100 < 11 || n%100 > 19) ? 2 : 3);",
	// 28: [one, few, other] (shi)
	28: "nplurals=3; plural=(n == 0 || n == 1 ? 0 : n >= 2 && n <= 10 ? 1 : 2);",
	// 29: [one, other] (tzm)
	29: "nplurals=2; plural=(n <= 1 || (n >= 11 && n <= 99) ? 0 : 1);",
}

// ExportPO writes target (paired with source for msgid source strings; source may be
// nil to fall back to target's own strings) as a deterministic GNU gettext .po file.
//
// Each entry uses msgctxt for the message key and msgid for the source text. CLDR
// plural entries emit msgid_plural and msgstr[0..n-1] ordered by PluralCategories(target.Locale),
// with a matching Plural-Forms header. When target's CLDR integer categories omit
// "zero" (or "other" for rules such as ru/pl) and either table supplies that form,
// a companion singular entry tagged with "#. nsgo-plural-form: <cat>" preserves it
// losslessly across round trips. Output contains no timestamps so round trips are byte-stable.
func ExportPO(w io.Writer, source, target *StringTable, opts POOptions) error {
	if err := ValidateStringTable(target); err != nil {
		return fmt.Errorf("l10n: PO export: %w", err)
	}
	if source != nil {
		if err := ValidateStringTable(source); err != nil {
			return fmt.Errorf("l10n: PO export source: %w", err)
		}
	}

	keyKind := make(map[string]bool) // false = string, true = plural
	if source != nil {
		for k := range source.Strings {
			keyKind[k] = false
		}
		for k := range source.Plurals {
			keyKind[k] = true
		}
	}
	for k := range target.Strings {
		if isPlural, exists := keyKind[k]; exists && isPlural {
			return fmt.Errorf("l10n: PO export: key %q is a string in %q and a plural in source %q", k, target.Locale, source.Locale)
		}
		keyKind[k] = false
	}
	for k := range target.Plurals {
		if isPlural, exists := keyKind[k]; exists && !isPlural {
			return fmt.Errorf("l10n: PO export: key %q is a plural in %q and a string in source %q", k, target.Locale, source.Locale)
		}
		keyKind[k] = true
	}

	var buf bytes.Buffer
	writePOHeader(&buf, opts.Project, target.Locale, gettextPluralFormsHeader(target.Locale))

	targetCats := PluralCategories(target.Locale)
	hasZeroCat := slices.Contains(targetCats, PluralZero)
	hasOtherCat := slices.Contains(targetCats, PluralOther)

	for _, k := range sortedKeys(keyKind) {
		buf.WriteByte('\n')
		if !keyKind[k] {
			writePOComments(&buf, opts.Comments[k], opts.References[k], "")
			srcText := ""
			if source != nil {
				srcText = source.Strings[k]
			}
			tgtText := target.Strings[k]
			if srcText == "" {
				srcText = tgtText
			}
			if srcText == "" {
				srcText = k
			}
			writePOField(&buf, "msgctxt", k)
			writePOField(&buf, "msgid", srcText)
			writePOField(&buf, "msgstr", tgtText)
			continue
		}

		var srcForms PluralForms
		if source != nil {
			srcForms = source.Plurals[k]
		}
		tgtForms := target.Plurals[k]

		// Companion explicit-zero entry when the target locale's CLDR integer categories
		// do not include PluralZero but either source or target defines Zero.
		if !hasZeroCat && (srcForms.Zero != "" || tgtForms.Zero != "") {
			writePOComments(&buf, opts.Comments[k], opts.References[k], "zero")
			zeroID := srcForms.Zero
			if zeroID == "" {
				zeroID = tgtForms.Zero
			}
			writePOField(&buf, "msgctxt", k)
			writePOField(&buf, "msgid", zeroID)
			writePOField(&buf, "msgstr", tgtForms.Zero)
			buf.WriteByte('\n')
		}

		// Main plural entry.
		writePOComments(&buf, opts.Comments[k], opts.References[k], "")
		srcSingular, srcPlural := poSourcePluralPair(k, srcForms, tgtForms)
		writePOField(&buf, "msgctxt", k)
		writePOField(&buf, "msgid", srcSingular)
		writePOField(&buf, "msgid_plural", srcPlural)
		for i, cat := range targetCats {
			writePOField(&buf, fmt.Sprintf("msgstr[%d]", i), pluralFormValue(tgtForms, cat))
		}

		// Companion explicit-other entry when the target locale's CLDR integer categories
		// omit PluralOther (rules such as ru/pl) yet target explicitly stores Other.
		if !hasOtherCat && tgtForms.Other != "" {
			buf.WriteByte('\n')
			writePOComments(&buf, opts.Comments[k], opts.References[k], "other")
			otherID := srcForms.Other
			if otherID == "" {
				otherID = tgtForms.Other
			}
			writePOField(&buf, "msgctxt", k)
			writePOField(&buf, "msgid", otherID)
			writePOField(&buf, "msgstr", tgtForms.Other)
		}
	}

	_, err := w.Write(buf.Bytes())
	return err
}

// ExportPOT writes a deterministic GNU gettext .pot template containing every key
// from source (which may be nil) plus any additional keys in extraKeys (for example
// keys extracted from Go source, scenes, screens, cutscenes, and data tables).
func ExportPOT(w io.Writer, source *StringTable, extraKeys []string, opts POOptions) error {
	if source != nil {
		if err := ValidateStringTable(source); err != nil {
			return fmt.Errorf("l10n: POT export source: %w", err)
		}
	}

	keyKind := make(map[string]bool) // false = string, true = plural
	if source != nil {
		for k := range source.Strings {
			keyKind[k] = false
		}
		for k := range source.Plurals {
			keyKind[k] = true
		}
	}
	for _, k := range extraKeys {
		if err := checkStringTableKey(k); err != nil {
			return fmt.Errorf("l10n: POT export: %w", err)
		}
		if _, exists := keyKind[k]; !exists {
			keyKind[k] = opts.PluralKeys[k]
		}
	}

	srcLocale := "en"
	if source != nil {
		srcLocale = source.Locale
	}
	srcCats := PluralCategories(srcLocale)
	hasZeroCat := slices.Contains(srcCats, PluralZero)
	hasOtherCat := slices.Contains(srcCats, PluralOther)

	var buf bytes.Buffer
	writePOHeader(&buf, opts.Project, "", gettextPluralFormsHeader(srcLocale))

	for _, k := range sortedKeys(keyKind) {
		buf.WriteByte('\n')
		if !keyKind[k] {
			writePOComments(&buf, opts.Comments[k], opts.References[k], "")
			srcText := k
			if source != nil {
				if v, ok := source.Strings[k]; ok && v != "" {
					srcText = v
				}
			}
			writePOField(&buf, "msgctxt", k)
			writePOField(&buf, "msgid", srcText)
			writePOField(&buf, "msgstr", "")
			continue
		}

		var srcForms PluralForms
		if source != nil {
			srcForms = source.Plurals[k]
		}
		if !hasZeroCat && srcForms.Zero != "" {
			writePOComments(&buf, opts.Comments[k], opts.References[k], "zero")
			writePOField(&buf, "msgctxt", k)
			writePOField(&buf, "msgid", srcForms.Zero)
			writePOField(&buf, "msgstr", "")
			buf.WriteByte('\n')
		}

		writePOComments(&buf, opts.Comments[k], opts.References[k], "")
		srcSingular, srcPlural := poSourcePluralPair(k, srcForms, PluralForms{})
		writePOField(&buf, "msgctxt", k)
		writePOField(&buf, "msgid", srcSingular)
		writePOField(&buf, "msgid_plural", srcPlural)
		for i := range len(srcCats) {
			writePOField(&buf, fmt.Sprintf("msgstr[%d]", i), "")
		}

		if !hasOtherCat && srcForms.Other != "" {
			buf.WriteByte('\n')
			writePOComments(&buf, opts.Comments[k], opts.References[k], "other")
			writePOField(&buf, "msgctxt", k)
			writePOField(&buf, "msgid", srcForms.Other)
			writePOField(&buf, "msgstr", "")
		}
	}

	_, err := w.Write(buf.Bytes())
	return err
}

func poSourcePluralPair(key string, src, tgt PluralForms) (singular, plural string) {
	pick := func(forms PluralForms) (string, string) {
		s := forms.One
		if s == "" {
			s = forms.Other
		}
		p := forms.Other
		if p == "" {
			p = forms.One
		}
		if s == "" || p == "" {
			for _, c := range canonicalPluralOrder {
				if v := pluralFormValue(forms, c); v != "" {
					if s == "" {
						s = v
					}
					if p == "" {
						p = v
					}
				}
			}
		}
		return s, p
	}
	singular, plural = pick(src)
	if singular == "" && plural == "" {
		singular, plural = pick(tgt)
	}
	if singular == "" {
		singular = key
	}
	if plural == "" {
		plural = singular
	}
	return singular, plural
}

func writePOHeader(buf *bytes.Buffer, project, locale, pluralForms string) {
	if project == "" {
		project = "nsgo-game"
	}
	buf.WriteString("msgid \"\"\n")
	buf.WriteString("msgstr \"\"\n")
	fmt.Fprintf(buf, "\"Project-Id-Version: %s\\n\"\n", escapePOString(project))
	if locale != "" {
		fmt.Fprintf(buf, "\"Language: %s\\n\"\n", escapePOString(locale))
	}
	buf.WriteString("\"MIME-Version: 1.0\\n\"\n")
	buf.WriteString("\"Content-Type: text/plain; charset=UTF-8\\n\"\n")
	buf.WriteString("\"Content-Transfer-Encoding: 8bit\\n\"\n")
	if pluralForms != "" {
		fmt.Fprintf(buf, "\"Plural-Forms: %s\\n\"\n", escapePOString(pluralForms))
	}
}

func writePOComments(buf *bytes.Buffer, comment string, refs []string, pluralForm string) {
	if comment != "" {
		for _, line := range strings.Split(comment, "\n") {
			if line == "" {
				buf.WriteString("#.\n")
			} else {
				buf.WriteString("#. ")
				buf.WriteString(line)
				buf.WriteByte('\n')
			}
		}
	}
	if pluralForm != "" {
		buf.WriteString("#. ")
		buf.WriteString(poPluralFormTag)
		buf.WriteByte(' ')
		buf.WriteString(pluralForm)
		buf.WriteByte('\n')
	}
	if len(refs) > 0 {
		sorted := slices.Clone(refs)
		slices.Sort(sorted)
		sorted = slices.Compact(sorted)
		for _, ref := range sorted {
			if ref == "" {
				continue
			}
			buf.WriteString("#: ")
			buf.WriteString(ref)
			buf.WriteByte('\n')
		}
	}
}

func writePOField(buf *bytes.Buffer, keyword, value string) {
	if !strings.ContainsRune(value, '\n') {
		buf.WriteString(keyword)
		buf.WriteString(" \"")
		buf.WriteString(escapePOString(value))
		buf.WriteString("\"\n")
		return
	}
	buf.WriteString(keyword)
	buf.WriteString(" \"\"\n")
	rest := value
	for rest != "" {
		idx := strings.IndexByte(rest, '\n')
		if idx < 0 {
			buf.WriteByte('"')
			buf.WriteString(escapePOString(rest))
			buf.WriteString("\"\n")
			break
		}
		chunk := rest[:idx+1]
		buf.WriteByte('"')
		buf.WriteString(escapePOString(chunk))
		buf.WriteString("\"\n")
		rest = rest[idx+1:]
	}
}

func escapePOString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\a':
			b.WriteString(`\a`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\v':
			b.WriteString(`\v`)
		case 0:
			b.WriteString(`\0`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func unescapePOQuoted(raw string, lineNum int) (string, error) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", fmt.Errorf("l10n: PO line %d: expected quoted string", lineNum)
	}
	inner := raw[1 : len(raw)-1]
	var b strings.Builder
	b.Grow(len(inner))
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if ch == '"' {
			return "", fmt.Errorf("l10n: PO line %d: unescaped quote inside string literal", lineNum)
		}
		if ch < 0x20 && ch != '\t' {
			return "", fmt.Errorf("l10n: PO line %d: unescaped control character 0x%02x in string literal", lineNum, ch)
		}
		if ch != '\\' {
			b.WriteByte(ch)
			continue
		}
		if i+1 >= len(inner) {
			return "", fmt.Errorf("l10n: PO line %d: unterminated escape sequence at end of string", lineNum)
		}
		i++
		switch inner[i] {
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'a':
			b.WriteByte('\a')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'v':
			b.WriteByte('\v')
		case '0':
			b.WriteByte(0)
		default:
			return "", fmt.Errorf("l10n: PO line %d: invalid escape sequence \"\\%c\"", lineNum, inner[i])
		}
	}
	return b.String(), nil
}

type poRawEntry struct {
	startLine   int
	msgctxt     string
	hasMsgctxt  bool
	msgid       string
	hasMsgid    bool
	msgidPlural string
	hasPlural   bool
	msgstr      string
	hasMsgstr   bool
	msgstrs     map[int]string
	comments    []string
	pluralTag   string
	fuzzy       bool
}

// ImportPO parses a GNU gettext .po file strictly and decodes its translated entries
// into a StringTable for locale.
//
// If locale is empty, the locale is read and normalized from the PO header's
// "Language:" field. If locale is non-empty, it must be a canonical BCP-47 tag and
// must agree with any non-empty "Language:" header in the file. Malformed escape
// sequences, unknown keywords, out-of-range msgstr[n] indices, duplicate keys or
// forms, and invalid message templates are refused. Entries marked "#, fuzzy" are
// recorded in POImportResult.Fuzzy and omitted from Table.
func ImportPO(r io.Reader, locale string) (*POImportResult, error) {
	raw, err := readBoundedExchange(r, "PO")
	if err != nil {
		return nil, err
	}
	if locale != "" {
		if err := ValidateLocale(locale); err != nil {
			return nil, fmt.Errorf("l10n: PO import locale %q: %w", locale, err)
		}
	}

	entries, err := parsePOEntries(raw)
	if err != nil {
		return nil, err
	}

	// Extract optional header entry (first entry with empty msgctxt, empty msgid, and msgstr).
	headerLocale := ""
	startIdx := 0
	if len(entries) > 0 && !entries[0].hasMsgctxt && entries[0].msgid == "" && !entries[0].hasPlural && entries[0].hasMsgstr {
		if lang := parsePOHeaderField(entries[0].msgstr, "Language"); lang != "" {
			norm := NormalizeLocale(lang)
			if err := ValidateLocale(norm); err != nil {
				return nil, fmt.Errorf("l10n: PO header Language %q: %w", lang, err)
			}
			headerLocale = norm
		}
		startIdx = 1
	}

	effectiveLocale := locale
	if effectiveLocale == "" {
		effectiveLocale = headerLocale
	} else if headerLocale != "" && headerLocale != effectiveLocale {
		return nil, fmt.Errorf("l10n: PO header Language %q does not match expected locale %q", headerLocale, effectiveLocale)
	}
	if effectiveLocale == "" {
		return nil, errors.New("l10n: PO import requires a Language header or explicit locale")
	}

	cats := PluralCategories(effectiveLocale)
	table := &StringTable{
		Version: StringTableVersion,
		Locale:  effectiveLocale,
	}
	comments := make(map[string]string)
	var fuzzyKeys []string
	type seenEntry struct {
		key  string
		form string // "" = plain string, "plural" = main plural, "zero"/"other" = companion
	}
	seen := make(map[seenEntry]int)
	type seenPluralKey struct {
		key string
		cat PluralCategory
	}
	seenPluralCat := make(map[seenPluralKey]int)
	keyIsPlural := make(map[string]bool)

	for _, e := range entries[startIdx:] {
		key := e.msgctxt
		if !e.hasMsgctxt {
			key = e.msgid
		}
		if err := checkStringTableKey(key); err != nil {
			return nil, fmt.Errorf("l10n: PO line %d: %w", e.startLine, err)
		}

		isCompanionPlural := false
		var companionCat PluralCategory
		if e.pluralTag != "" {
			if e.hasPlural {
				return nil, fmt.Errorf("l10n: PO line %d key %q: %s cannot be combined with msgid_plural", e.startLine, key, poPluralFormTag)
			}
			cat, ok := parsePluralCategoryName(e.pluralTag)
			if !ok {
				return nil, fmt.Errorf("l10n: PO line %d key %q: unknown %s %q", e.startLine, key, poPluralFormTag, e.pluralTag)
			}
			isCompanionPlural = true
			companionCat = cat
		}

		entryPlural := e.hasPlural || isCompanionPlural
		if prevPlural, exists := keyIsPlural[key]; exists && prevPlural != entryPlural {
			return nil, fmt.Errorf("l10n: PO line %d key %q mixes plain string and plural entries", e.startLine, key)
		}
		keyIsPlural[key] = entryPlural

		formTag := ""
		if e.hasPlural {
			formTag = "plural"
		} else if isCompanionPlural {
			formTag = e.pluralTag
		}
		sk := seenEntry{key: key, form: formTag}
		if prevLine, dup := seen[sk]; dup {
			return nil, fmt.Errorf("l10n: PO line %d repeats key %q (first on line %d)", e.startLine, key, prevLine)
		}
		seen[sk] = e.startLine

		if len(e.comments) > 0 {
			if _, exists := comments[key]; !exists {
				comments[key] = strings.Join(e.comments, "\n")
			}
		}

		if e.fuzzy {
			if !slices.Contains(fuzzyKeys, key) {
				fuzzyKeys = append(fuzzyKeys, key)
			}
			continue
		}

		if e.hasPlural {
			if len(e.msgstrs) == 0 {
				return nil, fmt.Errorf("l10n: PO line %d key %q: plural entry requires msgstr[n] lines", e.startLine, key)
			}
			indices := make([]int, 0, len(e.msgstrs))
			for idx := range e.msgstrs {
				indices = append(indices, idx)
			}
			slices.Sort(indices)
			forms := table.Plurals[key]
			anySet := false
			for _, idx := range indices {
				val := e.msgstrs[idx]
				if idx < 0 || idx >= len(cats) {
					return nil, fmt.Errorf("l10n: PO line %d key %q: msgstr[%d] out of range for locale %q (nplurals=%d)", e.startLine, key, idx, effectiveLocale, len(cats))
				}
				pk := seenPluralKey{key: key, cat: cats[idx]}
				if prevLine, dup := seenPluralCat[pk]; dup {
					return nil, fmt.Errorf("l10n: PO line %d key %q: duplicate plural form %q (first on line %d)", e.startLine, key, cats[idx], prevLine)
				}
				seenPluralCat[pk] = e.startLine
				if val == "" {
					continue
				}
				setPluralFormValue(&forms, cats[idx], val)
				anySet = true
			}
			if anySet {
				if table.Plurals == nil {
					table.Plurals = make(map[string]PluralForms)
				}
				table.Plurals[key] = forms
			}
			continue
		}

		if !e.hasMsgstr {
			return nil, fmt.Errorf("l10n: PO line %d key %q: missing msgstr", e.startLine, key)
		}
		if isCompanionPlural {
			pk := seenPluralKey{key: key, cat: companionCat}
			if prevLine, dup := seenPluralCat[pk]; dup {
				return nil, fmt.Errorf("l10n: PO line %d key %q: duplicate plural form %q (first on line %d)", e.startLine, key, companionCat, prevLine)
			}
			seenPluralCat[pk] = e.startLine
		}
		if e.msgstr == "" {
			continue
		}
		if isCompanionPlural {
			if table.Plurals == nil {
				table.Plurals = make(map[string]PluralForms)
			}
			forms := table.Plurals[key]
			setPluralFormValue(&forms, companionCat, e.msgstr)
			table.Plurals[key] = forms
		} else {
			if table.Strings == nil {
				table.Strings = make(map[string]string)
			}
			table.Strings[key] = e.msgstr
		}
	}

	if err := ValidateStringTable(table); err != nil {
		return nil, fmt.Errorf("l10n: PO import locale %q: %w", effectiveLocale, err)
	}
	slices.Sort(fuzzyKeys)
	if len(comments) == 0 {
		comments = nil
	}
	return &POImportResult{
		Locale:   effectiveLocale,
		Table:    table,
		Comments: comments,
		Fuzzy:    fuzzyKeys,
	}, nil
}

func parsePOHeaderField(header, name string) string {
	prefix := strings.ToLower(name) + ":"
	for _, line := range strings.Split(header, "\n") {
		if len(line) >= len(prefix) && strings.EqualFold(line[:len(prefix)], prefix) {
			return strings.TrimSpace(line[len(prefix):])
		}
	}
	return ""
}

type poActiveField uint8

const (
	poFieldNone poActiveField = iota
	poFieldMsgctxt
	poFieldMsgid
	poFieldMsgidPlural
	poFieldMsgstr
	poFieldMsgstrPlural
)

func parsePOEntries(data []byte) ([]poRawEntry, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	// Allow long individual PO lines up to 4 MiB (bounded overall by maxExchangeBytes).
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)

	var entries []poRawEntry
	var cur poRawEntry
	inEntry := false
	active := poFieldNone
	activePluralIdx := -1
	lineNum := 0

	flush := func() error {
		if !inEntry {
			return nil
		}
		if !cur.hasMsgid {
			// Comment-only trailing block (or obsolete-only block) with no directives: ignore.
			if !cur.hasMsgctxt && !cur.hasPlural && !cur.hasMsgstr && len(cur.msgstrs) == 0 {
				cur = poRawEntry{}
				inEntry = false
				active = poFieldNone
				return nil
			}
			return fmt.Errorf("l10n: PO line %d: entry is missing msgid", cur.startLine)
		}
		entries = append(entries, cur)
		cur = poRawEntry{}
		inEntry = false
		active = poFieldNone
		activePluralIdx = -1
		return nil
	}

	appendToActive := func(s string) {
		switch active {
		case poFieldMsgctxt:
			cur.msgctxt += s
		case poFieldMsgid:
			cur.msgid += s
		case poFieldMsgidPlural:
			cur.msgidPlural += s
		case poFieldMsgstr:
			cur.msgstr += s
		case poFieldMsgstrPlural:
			cur.msgstrs[activePluralIdx] += s
		}
	}

	for sc.Scan() {
		lineNum++
		line := strings.TrimRight(sc.Text(), "\r")
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}

		// Comments.
		if trimmed[0] == '#' {
			// If a comment starts after we already saw directives, it begins a new entry.
			if inEntry && (cur.hasMsgctxt || cur.hasMsgid || cur.hasPlural || cur.hasMsgstr || len(cur.msgstrs) > 0) {
				if err := flush(); err != nil {
					return nil, err
				}
			}
			if !inEntry {
				inEntry = true
				cur.startLine = lineNum
			}
			active = poFieldNone
			if len(trimmed) == 1 {
				continue
			}
			switch trimmed[1] {
			case '~', '|':
				// Obsolete (#~) or previous-msgid (#|) lines: skip cleanly.
				continue
			case '.':
				note := strings.TrimPrefix(trimmed[2:], " ")
				if after, ok := strings.CutPrefix(note, poPluralFormTag); ok {
					cur.pluralTag = strings.TrimSpace(after)
				} else {
					cur.comments = append(cur.comments, note)
				}
			case ',':
				for _, flag := range strings.Split(trimmed[2:], ",") {
					if strings.TrimSpace(flag) == "fuzzy" {
						cur.fuzzy = true
					}
				}
			case ':':
				// Source file:line reference comment.
			case ' ', '\t':
				// Translator comment (# ...).
				note := strings.TrimSpace(trimmed[1:])
				if note != "" {
					cur.comments = append(cur.comments, note)
				}
			}
			continue
		}

		// String continuation line.
		if trimmed[0] == '"' {
			if active == poFieldNone {
				return nil, fmt.Errorf("l10n: PO line %d: unexpected string continuation without a keyword", lineNum)
			}
			val, err := unescapePOQuoted(trimmed, lineNum)
			if err != nil {
				return nil, err
			}
			appendToActive(val)
			continue
		}

		// Keyword directive.
		spaceIdx := strings.IndexAny(trimmed, " \t")
		if spaceIdx < 0 {
			return nil, fmt.Errorf("l10n: PO line %d: malformed directive %q", lineNum, trimmed)
		}
		kw := trimmed[:spaceIdx]
		rest := strings.TrimSpace(trimmed[spaceIdx+1:])
		val, err := unescapePOQuoted(rest, lineNum)
		if err != nil {
			return nil, err
		}

		// Start a new entry if a new msgctxt or msgid appears after an earlier directive.
		if inEntry && ((kw == "msgctxt" && (cur.hasMsgctxt || cur.hasMsgid)) || (kw == "msgid" && cur.hasMsgid)) {
			if err := flush(); err != nil {
				return nil, err
			}
		}
		if !inEntry {
			inEntry = true
			cur.startLine = lineNum
		}

		switch {
		case kw == "msgctxt":
			if cur.hasMsgctxt || cur.hasMsgid {
				return nil, fmt.Errorf("l10n: PO line %d: unexpected msgctxt", lineNum)
			}
			cur.hasMsgctxt = true
			cur.msgctxt = val
			active = poFieldMsgctxt

		case kw == "msgid":
			if cur.hasMsgid {
				return nil, fmt.Errorf("l10n: PO line %d: duplicate msgid in entry", lineNum)
			}
			cur.hasMsgid = true
			cur.msgid = val
			active = poFieldMsgid

		case kw == "msgid_plural":
			if !cur.hasMsgid || cur.hasPlural {
				return nil, fmt.Errorf("l10n: PO line %d: unexpected msgid_plural", lineNum)
			}
			cur.hasPlural = true
			cur.msgidPlural = val
			active = poFieldMsgidPlural

		case kw == "msgstr":
			if !cur.hasMsgid || cur.hasPlural || cur.hasMsgstr {
				return nil, fmt.Errorf("l10n: PO line %d: unexpected msgstr", lineNum)
			}
			cur.hasMsgstr = true
			cur.msgstr = val
			active = poFieldMsgstr

		case strings.HasPrefix(kw, "msgstr[") && strings.HasSuffix(kw, "]"):
			if !cur.hasPlural {
				return nil, fmt.Errorf("l10n: PO line %d: %s without preceding msgid_plural", lineNum, kw)
			}
			idxStr := kw[len("msgstr[") : len(kw)-1]
			if idxStr == "" || !isASCIIDigits(idxStr) {
				return nil, fmt.Errorf("l10n: PO line %d: invalid plural index in %q", lineNum, kw)
			}
			idx, parseErr := strconv.Atoi(idxStr)
			if parseErr != nil || idx < 0 {
				return nil, fmt.Errorf("l10n: PO line %d: invalid plural index in %q", lineNum, kw)
			}
			if cur.msgstrs == nil {
				cur.msgstrs = make(map[int]string)
			}
			if _, dup := cur.msgstrs[idx]; dup {
				return nil, fmt.Errorf("l10n: PO line %d: duplicate %s", lineNum, kw)
			}
			cur.msgstrs[idx] = val
			active = poFieldMsgstrPlural
			activePluralIdx = idx

		default:
			return nil, fmt.Errorf("l10n: PO line %d: unknown keyword %q", lineNum, kw)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("l10n: PO import: %w", err)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return entries, nil
}
