package l10n

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strings"
)

// maxExchangeBytes bounds the size of a single CSV or PO input read by import
// functions so malformed or untrusted files cannot exhaust memory.
const maxExchangeBytes = 64 << 20 // 64 MiB

// readBoundedExchange reads at most maxExchangeBytes from r and refuses inputs
// exceeding that limit.
func readBoundedExchange(r io.Reader, format string) ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("l10n: %s import: nil reader", format)
	}
	data, err := io.ReadAll(io.LimitReader(r, maxExchangeBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxExchangeBytes {
		return nil, fmt.Errorf("l10n: %s import exceeds %d byte limit", format, maxExchangeBytes)
	}
	// Strip optional UTF-8 BOM emitted by spreadsheet tools such as Excel.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	return data, nil
}

// ExportCSV writes a key/locale table: a header row "key" followed by locales in the given order, then one row per key in sorted order. A locale a key has no text for is written as an empty cell.
func ExportCSV(w io.Writer, locales []string, rows map[string]map[string]string) error {
	if err := checkCSVHeader(locales); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	header := append([]string{"key"}, locales...)
	if err := cw.Write(header); err != nil {
		return err
	}
	keys := make([]string, 0, len(rows))
	for k := range rows {
		if k == "" {
			return fmt.Errorf("l10n: CSV export: empty key")
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := []string{k}
		for _, l := range locales {
			r = append(r, rows[k][l])
		}
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ImportCSV reads a table ExportCSV wrote and returns its locales in column order and its rows by key. A header that does not start with "key", a locale column that is not a canonical BCP-47 tag or appears twice, a row with the wrong number of columns, an empty key and a key on more than one row are refused.
func ImportCSV(r io.Reader) ([]string, map[string]map[string]string, error) {
	raw, err := readBoundedExchange(r, "CSV")
	if err != nil {
		return nil, nil, err
	}
	cr := csv.NewReader(bytes.NewReader(raw))
	h, err := cr.Read()
	if err != nil {
		return nil, nil, err
	}
	if len(h) < 2 || h[0] != "key" {
		return nil, nil, fmt.Errorf("l10n: CSV header must be key followed by at least one locale")
	}
	locales := h[1:]
	if err := checkCSVHeader(locales); err != nil {
		return nil, nil, err
	}
	rows := map[string]map[string]string{}
	for {
		rec, e := cr.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, nil, e
		}
		line, _ := cr.FieldPos(0)
		if len(rec) != len(h) {
			return nil, nil, fmt.Errorf("l10n: CSV line %d has %d columns, want %d", line, len(rec), len(h))
		}
		if rec[0] == "" {
			return nil, nil, fmt.Errorf("l10n: CSV line %d has an empty key", line)
		}
		if _, dup := rows[rec[0]]; dup {
			return nil, nil, fmt.Errorf("l10n: CSV line %d repeats key %q", line, rec[0])
		}
		m := make(map[string]string, len(locales))
		for i, l := range locales {
			m[l] = rec[i+1]
		}
		rows[rec[0]] = m
	}
	return locales, rows, nil
}

// CSVOptions configures ExportTablesCSV and ImportTablesCSV.
type CSVOptions struct {
	// Context maps message keys to optional translator notes written in the
	// "context" CSV column on export.
	Context map[string]string
	// DisableFormulaGuard disables spreadsheet formula injection neutralization
	// on CSV cells starting with '=', '+', '-', '@', '\t', or '\r'. By default
	// (false), ExportTablesCSV prepends a single quote (') to cells matching
	// ^'*[=+\-@\t\r] and ImportTablesCSV strips one leading quote from cells
	// matching ^'+[=+\-@\t\r], which is bijective and lossless across round trips.
	DisableFormulaGuard bool
}

// CSVImportResult holds the string tables and optional translator notes decoded
// by ImportTablesCSV.
type CSVImportResult struct {
	// Locales lists the locale columns in the order they appeared in the CSV header.
	Locales []string
	// Tables maps each normalized BCP-47 locale tag in Locales to its StringTable.
	Tables map[string]*StringTable
	// Context maps message keys to non-empty translator notes read from the
	// optional "context" column.
	Context map[string]string
}

func isFormulaTrigger(b byte) bool {
	return b == '=' || b == '+' || b == '-' || b == '@' || b == '\t' || b == '\r'
}

// guardCSVFormula neutralizes spreadsheet formula injection bijectively:
// any string matching ^'*[=+\-@\t\r] receives one leading single quote.
func guardCSVFormula(s string) string {
	i := 0
	for i < len(s) && s[i] == '\'' {
		i++
	}
	if i < len(s) && isFormulaTrigger(s[i]) {
		return "'" + s
	}
	return s
}

// unguardCSVFormula is the exact inverse of guardCSVFormula on exported CSVs:
// any string matching ^'+[=+\-@\t\r] drops one leading single quote.
func unguardCSVFormula(s string) string {
	if len(s) == 0 || s[0] != '\'' {
		return s
	}
	i := 0
	for i < len(s) && s[i] == '\'' {
		i++
	}
	if i < len(s) && isFormulaTrigger(s[i]) {
		return s[1:]
	}
	return s
}

func parsePluralCategoryName(name string) (PluralCategory, bool) {
	switch name {
	case "zero":
		return PluralZero, true
	case "one":
		return PluralOne, true
	case "two":
		return PluralTwo, true
	case "few":
		return PluralFew, true
	case "many":
		return PluralMany, true
	case "other":
		return PluralOther, true
	default:
		return PluralOther, false
	}
}

func pluralFormValue(forms PluralForms, cat PluralCategory) string {
	switch cat {
	case PluralZero:
		return forms.Zero
	case PluralOne:
		return forms.One
	case PluralTwo:
		return forms.Two
	case PluralFew:
		return forms.Few
	case PluralMany:
		return forms.Many
	case PluralOther:
		return forms.Other
	default:
		return ""
	}
}

func setPluralFormValue(forms *PluralForms, cat PluralCategory, val string) {
	switch cat {
	case PluralZero:
		forms.Zero = val
	case PluralOne:
		forms.One = val
	case PluralTwo:
		forms.Two = val
	case PluralFew:
		forms.Few = val
	case PluralMany:
		forms.Many = val
	case PluralOther:
		forms.Other = val
	}
}

// ExportTablesCSV writes one or more StringTables as a deterministic CSV file.
//
// When no table contains plural keys, the header is "key,context,<locales...>".
// When any table contains plural keys, the header is "key,plural,context,<locales...>",
// with an empty plural cell for plain strings and one row per non-empty CLDR plural
// category (zero, one, two, few, many, other) for plural keys. Locales are written in
// the order of tables, keys are sorted lexicographically, and cells starting with
// spreadsheet formula characters are neutralized unless opts.DisableFormulaGuard is set.
func ExportTablesCSV(w io.Writer, tables []*StringTable, opts CSVOptions) error {
	if len(tables) == 0 {
		return errors.New("l10n: CSV export requires at least one string table")
	}
	locales := make([]string, 0, len(tables))
	byLocale := make(map[string]*StringTable, len(tables))
	keyKind := make(map[string]bool) // false = string, true = plural
	hasPlurals := false

	for _, t := range tables {
		if err := ValidateStringTable(t); err != nil {
			return fmt.Errorf("l10n: CSV export: %w", err)
		}
		if _, dup := byLocale[t.Locale]; dup {
			return fmt.Errorf("l10n: CSV export: duplicate locale %q", t.Locale)
		}
		locales = append(locales, t.Locale)
		byLocale[t.Locale] = t
		for _, k := range sortedKeys(t.Strings) {
			if isPlural, exists := keyKind[k]; exists && isPlural {
				return fmt.Errorf("l10n: CSV export: key %q is a string in %q and a plural in another locale", k, t.Locale)
			}
			keyKind[k] = false
		}
		for _, k := range sortedKeys(t.Plurals) {
			if isPlural, exists := keyKind[k]; exists && !isPlural {
				return fmt.Errorf("l10n: CSV export: key %q is a plural in %q and a string in another locale", k, t.Locale)
			}
			keyKind[k] = true
			hasPlurals = true
		}
	}

	guard := func(s string) string {
		if opts.DisableFormulaGuard {
			return s
		}
		return guardCSVFormula(s)
	}

	cw := csv.NewWriter(w)
	var header []string
	if hasPlurals {
		header = append([]string{"key", "plural", "context"}, locales...)
	} else {
		header = append([]string{"key", "context"}, locales...)
	}
	if err := cw.Write(header); err != nil {
		return err
	}

	keys := sortedKeys(keyKind)
	for _, k := range keys {
		ctxNote := guard(opts.Context[k])
		if !keyKind[k] {
			row := make([]string, 0, len(header))
			row = append(row, guard(k))
			if hasPlurals {
				row = append(row, "")
			}
			row = append(row, ctxNote)
			for _, loc := range locales {
				row = append(row, guard(byLocale[loc].Strings[k]))
			}
			if err := cw.Write(row); err != nil {
				return err
			}
			continue
		}
		// Plural key: emit one row per CLDR category that is non-empty in at least one locale.
		for _, cat := range canonicalPluralOrder {
			anyNonEmpty := false
			for _, loc := range locales {
				if pluralFormValue(byLocale[loc].Plurals[k], cat) != "" {
					anyNonEmpty = true
					break
				}
			}
			if !anyNonEmpty {
				continue
			}
			row := make([]string, 0, len(header))
			row = append(row, guard(k), cat.String(), ctxNote)
			for _, loc := range locales {
				row = append(row, guard(pluralFormValue(byLocale[loc].Plurals[k], cat)))
			}
			if err := cw.Write(row); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

// ImportTablesCSV reads a CSV file produced by ExportTablesCSV (or a hand-authored
// CSV with header "key,[plural,][context,]<locales...>") into per-locale StringTables.
//
// Unknown or non-canonical locale columns, duplicate locales, wrong column counts,
// invalid keys, invalid CLDR plural categories, duplicate (key, plural) rows, keys
// mixed as both plain string and plural, and invalid message templates are refused.
func ImportTablesCSV(r io.Reader, opts CSVOptions) (*CSVImportResult, error) {
	raw, err := readBoundedExchange(r, "CSV")
	if err != nil {
		return nil, err
	}
	cr := csv.NewReader(bytes.NewReader(raw))
	cr.FieldsPerRecord = -1

	h, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("l10n: CSV import: %w", err)
	}
	if len(h) < 2 || h[0] != "key" {
		return nil, errors.New("l10n: CSV header must start with \"key\" followed by optional \"plural\"/\"context\" and at least one locale")
	}

	pluralCol := -1
	contextCol := -1
	idx := 1
	for idx < len(h) {
		switch h[idx] {
		case "plural":
			if pluralCol >= 0 {
				return nil, errors.New("l10n: CSV header repeats \"plural\" column")
			}
			pluralCol = idx
			idx++
		case "context":
			if contextCol >= 0 {
				return nil, errors.New("l10n: CSV header repeats \"context\" column")
			}
			contextCol = idx
			idx++
		default:
			goto doneMeta
		}
	}
doneMeta:
	if idx >= len(h) {
		return nil, errors.New("l10n: CSV header must include at least one locale column")
	}
	locales := make([]string, 0, len(h)-idx)
	localeCols := make([]int, 0, len(h)-idx)
	for c := idx; c < len(h); c++ {
		col := h[c]
		if col == "key" || col == "plural" || col == "context" {
			return nil, fmt.Errorf("l10n: CSV metadata column %q must precede locale columns", col)
		}
		if err := ValidateLocale(col); err != nil {
			return nil, fmt.Errorf("l10n: CSV locale column %q: %w", col, err)
		}
		if slices.Contains(locales, col) {
			return nil, fmt.Errorf("l10n: CSV locale column %q appears twice", col)
		}
		locales = append(locales, col)
		localeCols = append(localeCols, c)
	}

	unguard := func(s string) string {
		if opts.DisableFormulaGuard {
			return s
		}
		return unguardCSVFormula(s)
	}

	tables := make(map[string]*StringTable, len(locales))
	for _, loc := range locales {
		tables[loc] = &StringTable{
			Version: StringTableVersion,
			Locale:  loc,
		}
	}
	contexts := make(map[string]string)
	type rowKey struct {
		key string
		cat string
	}
	seenRows := make(map[rowKey]int)
	keyKind := make(map[string]bool) // false = string, true = plural

	for {
		rec, e := cr.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, fmt.Errorf("l10n: CSV import: %w", e)
		}
		line, _ := cr.FieldPos(0)
		if len(rec) != len(h) {
			return nil, fmt.Errorf("l10n: CSV line %d has %d columns, want %d", line, len(rec), len(h))
		}
		key := unguard(rec[0])
		if err := checkStringTableKey(key); err != nil {
			return nil, fmt.Errorf("l10n: CSV line %d: %w", line, err)
		}
		var catStr string
		var cat PluralCategory
		isPlural := false
		if pluralCol >= 0 {
			catStr = strings.TrimSpace(rec[pluralCol])
			if catStr != "" {
				parsedCat, ok := parsePluralCategoryName(catStr)
				if !ok {
					return nil, fmt.Errorf("l10n: CSV line %d key %q: unknown CLDR plural category %q", line, key, catStr)
				}
				cat = parsedCat
				isPlural = true
			}
		}
		if prevPlural, exists := keyKind[key]; exists && prevPlural != isPlural {
			return nil, fmt.Errorf("l10n: CSV line %d key %q mixes plain string and plural rows", line, key)
		}
		keyKind[key] = isPlural
		rk := rowKey{key: key, cat: catStr}
		if prevLine, dup := seenRows[rk]; dup {
			if isPlural {
				return nil, fmt.Errorf("l10n: CSV line %d repeats key %q plural %q (first on line %d)", line, key, catStr, prevLine)
			}
			return nil, fmt.Errorf("l10n: CSV line %d repeats key %q (first on line %d)", line, key, prevLine)
		}
		seenRows[rk] = line

		if contextCol >= 0 {
			if note := unguard(rec[contextCol]); note != "" {
				if _, exists := contexts[key]; !exists {
					contexts[key] = note
				}
			}
		}

		for i, loc := range locales {
			val := unguard(rec[localeCols[i]])
			if val == "" {
				continue
			}
			tbl := tables[loc]
			if isPlural {
				if tbl.Plurals == nil {
					tbl.Plurals = make(map[string]PluralForms)
				}
				forms := tbl.Plurals[key]
				setPluralFormValue(&forms, cat, val)
				tbl.Plurals[key] = forms
			} else {
				if tbl.Strings == nil {
					tbl.Strings = make(map[string]string)
				}
				tbl.Strings[key] = val
			}
		}
	}

	for _, loc := range locales {
		if err := ValidateStringTable(tables[loc]); err != nil {
			return nil, fmt.Errorf("l10n: CSV import locale %q: %w", loc, err)
		}
	}
	if len(contexts) == 0 {
		contexts = nil
	}
	return &CSVImportResult{
		Locales: locales,
		Tables:  tables,
		Context: contexts,
	}, nil
}

// ValidateTablePlaceholders verifies that every translated string and plural form
// in target preserves the placeholders, select branch keys, and placeholder styles
// of source, and does not change a key between plain string and plural form.
// Errors name both the target locale and message key.
func ValidateTablePlaceholders(source, target *StringTable) error {
	if target == nil {
		return errors.New("l10n: nil target string table")
	}
	if err := ValidateStringTable(target); err != nil {
		return fmt.Errorf("l10n: locale %q: %w", target.Locale, err)
	}
	if source == nil || source == target || source.Locale == target.Locale {
		return nil
	}
	if err := ValidateStringTable(source); err != nil {
		return fmt.Errorf("l10n: source locale %q: %w", source.Locale, err)
	}

	for _, k := range sortedKeys(target.Strings) {
		if _, isPluralInSrc := source.Plurals[k]; isPluralInSrc {
			return fmt.Errorf("l10n: locale %q key %q: defined as a string, but source locale %q defines it as a plural", target.Locale, k, source.Locale)
		}
		srcText, ok := source.Strings[k]
		if !ok {
			continue
		}
		if err := ValidatePlaceholders(srcText, target.Strings[k]); err != nil {
			return fmt.Errorf("l10n: locale %q key %q: %w", target.Locale, k, err)
		}
	}

	for _, k := range sortedKeys(target.Plurals) {
		if _, isStrInSrc := source.Strings[k]; isStrInSrc {
			return fmt.Errorf("l10n: locale %q key %q: defined as a plural, but source locale %q defines it as a string", target.Locale, k, source.Locale)
		}
		srcForms, ok := source.Plurals[k]
		if !ok {
			continue
		}
		tgtForms := target.Plurals[k]
		var formErr error
		tgtForms.EachForm(func(cat PluralCategory, tgtTmpl string) {
			if formErr != nil {
				return
			}
			srcTmpl := referencePluralForm(srcForms, cat)
			if srcTmpl == "" {
				return
			}
			if err := ValidatePlaceholders(srcTmpl, tgtTmpl); err != nil {
				formErr = fmt.Errorf("l10n: locale %q key %q (plural %q): %w", target.Locale, k, cat, err)
			}
		})
		if formErr != nil {
			return formErr
		}
	}

	if mismatches := CheckPlaceholderStyles(source, target); len(mismatches) > 0 {
		m := mismatches[0]
		gotStyle, wantStyle := m.Style, m.BaseStyle
		if m.Locale != target.Locale {
			gotStyle, wantStyle = m.BaseStyle, m.Style
		}
		if m.IsPlural {
			return fmt.Errorf("l10n: locale %q key %q (plural %q): placeholder {%s} uses style %q, want %q (from source locale %q)",
				target.Locale, m.Key, m.PluralCategory, m.Placeholder, DisplayStyle(gotStyle), DisplayStyle(wantStyle), source.Locale)
		}
		return fmt.Errorf("l10n: locale %q key %q: placeholder {%s} uses style %q, want %q (from source locale %q)",
			target.Locale, m.Key, m.Placeholder, DisplayStyle(gotStyle), DisplayStyle(wantStyle), source.Locale)
	}
	return nil
}

// referencePluralForm picks the source plural form to validate target category cat against:
// exact zero/one match when present in source, else source's other (or one, or first non-empty form).
func referencePluralForm(src PluralForms, cat PluralCategory) string {
	switch cat {
	case PluralZero:
		if src.Zero != "" {
			return src.Zero
		}
	case PluralOne:
		if src.One != "" {
			return src.One
		}
	}
	if v := pluralFormValue(src, cat); v != "" {
		return v
	}
	if src.Other != "" {
		return src.Other
	}
	if src.One != "" {
		return src.One
	}
	for _, c := range canonicalPluralOrder {
		if v := pluralFormValue(src, c); v != "" {
			return v
		}
	}
	return ""
}

// MergeStringTable merges incoming's non-empty string and plural entries on top
// of a clone of existing (which may be nil) and validates the resulting table.
// Entries absent from incoming are preserved from existing, and empty plural
// categories in incoming do not erase existing forms.
func MergeStringTable(existing, incoming *StringTable) (*StringTable, error) {
	if incoming == nil {
		return nil, errors.New("l10n: nil incoming string table")
	}
	if err := ValidateStringTable(incoming); err != nil {
		return nil, err
	}
	out := &StringTable{
		Version: StringTableVersion,
		Locale:  incoming.Locale,
	}
	if existing != nil {
		if err := ValidateStringTable(existing); err != nil {
			return nil, err
		}
		if existing.Locale != incoming.Locale {
			return nil, fmt.Errorf("l10n: cannot merge locale %q into %q", incoming.Locale, existing.Locale)
		}
		if len(existing.Strings) > 0 {
			out.Strings = maps.Clone(existing.Strings)
		}
		if len(existing.Plurals) > 0 {
			out.Plurals = maps.Clone(existing.Plurals)
		}
	}
	for _, k := range sortedKeys(incoming.Strings) {
		v := incoming.Strings[k]
		if _, isPlural := out.Plurals[k]; isPlural {
			return nil, fmt.Errorf("l10n: locale %q key %q is a string in import but a plural in existing table", out.Locale, k)
		}
		if out.Strings == nil {
			out.Strings = make(map[string]string)
		}
		out.Strings[k] = v
	}
	for _, k := range sortedKeys(incoming.Plurals) {
		forms := incoming.Plurals[k]
		if _, isStr := out.Strings[k]; isStr {
			return nil, fmt.Errorf("l10n: locale %q key %q is a plural in import but a string in existing table", out.Locale, k)
		}
		if out.Plurals == nil {
			out.Plurals = make(map[string]PluralForms)
		}
		merged := out.Plurals[k]
		forms.EachForm(func(cat PluralCategory, tmpl string) {
			setPluralFormValue(&merged, cat, tmpl)
		})
		out.Plurals[k] = merged
	}
	if err := ValidateStringTable(out); err != nil {
		return nil, err
	}
	return out, nil
}

func checkCSVHeader(locales []string) error {
	for i, l := range locales {
		if err := ValidateLocale(l); err != nil {
			return fmt.Errorf("l10n: CSV locale column %q: %w", l, err)
		}
		if slices.Contains(locales[:i], l) {
			return fmt.Errorf("l10n: CSV locale column %q appears twice", l)
		}
	}
	return nil
}

// ValidatePlaceholders reports an error unless translated matches source's placeholders.
// For plain/styled templates without inline plural or select branches, translated must use
// the exact same placeholders as source, each as many times. For templates with inline
// plural or select choices, translated must use the same set of placeholder names and select
// branch keys (allowing different branch counts across locales). Doubled braces ("{{", "}}")
// are literal braces, as in Catalog.Format.
func ValidatePlaceholders(source, translated string) error {
	srcPM, srcErr := parseMessage(source)
	trPM, trErr := parseMessage(translated)
	if srcErr == nil && trErr == nil {
		srcSig := newMessageSignature()
		srcSig.addParts(srcPM.parts)
		trSig := newMessageSignature()
		trSig.addParts(trPM.parts)
		if srcSig.hasBranching || trSig.hasBranching {
			for _, ph := range sortedKeys(srcSig.placeholders) {
				if _, ok := trSig.placeholders[ph]; !ok {
					return fmt.Errorf("l10n: placeholder {%s} is missing from translation", ph)
				}
			}
			for _, ph := range sortedKeys(trSig.placeholders) {
				if _, ok := srcSig.placeholders[ph]; !ok {
					return fmt.Errorf("l10n: unexpected placeholder {%s} in translation", ph)
				}
			}
			selectVars := make(map[string]struct{})
			for v := range srcSig.selectKeys {
				selectVars[v] = struct{}{}
			}
			for v := range trSig.selectKeys {
				selectVars[v] = struct{}{}
			}
			for _, v := range sortedKeys(selectVars) {
				for _, sk := range sortedKeys(srcSig.selectKeys[v]) {
					if _, ok := trSig.selectKeys[v][sk]; !ok {
						return fmt.Errorf("l10n: select {%s} is missing branch %q", v, sk)
					}
				}
				for _, sk := range sortedKeys(trSig.selectKeys[v]) {
					if _, ok := srcSig.selectKeys[v][sk]; !ok {
						return fmt.Errorf("l10n: select {%s} has unexpected branch %q", v, sk)
					}
				}
			}
			return nil
		}
	}
	want := placeholders(source)
	got := placeholders(translated)
	names := make([]string, 0, len(want)+len(got))
	for k := range want {
		names = append(names, k)
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		if got[k] != want[k] {
			return fmt.Errorf("l10n: placeholder {%s} appears %d times, want %d", k, got[k], want[k])
		}
	}
	return nil
}

// placeholders counts the {name} and {name, style[, option]} placeholders of tmpl with the same rules as StripPlaceholders.
func placeholders(tmpl string) map[string]int {
	m := map[string]int{}
	for i := 0; i < len(tmpl); {
		switch tmpl[i] {
		case '{':
			if i+1 < len(tmpl) && tmpl[i+1] == '{' {
				i += 2
				continue
			}
			end := -1
			for j := i + 1; j < len(tmpl); j++ {
				if ch := tmpl[j]; ch == '}' {
					end = j
					break
				} else if ch == '{' || ch == '\n' || ch == '\r' {
					break
				}
			}
			if end > i+1 {
				raw := tmpl[i+1 : end]
				if ph, err := parsePlaceholder(raw); err == nil {
					m[ph.Canonical()]++
				} else {
					m[raw]++
				}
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
	return m
}
