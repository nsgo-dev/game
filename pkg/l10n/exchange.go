package l10n

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"sort"
)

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
	cr := csv.NewReader(r)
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

// ValidatePlaceholders reports an error unless translated uses exactly the {name} placeholders of source, each as many times. Doubled braces ("{{", "}}") are literal braces, as in Catalog.T.
func ValidatePlaceholders(source, translated string) error {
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
