package l10n

import (
	"bytes"
	"strings"
	"testing"
)

func TestCSVExchangeAndPlaceholders(t *testing.T) {
	rows := map[string]map[string]string{"b": {"en": "B", "ja": "ビー"}, "a": {"en": "A, \"quoted\"\nline", "ja": "エー"}}
	var b bytes.Buffer
	if err := ExportCSV(&b, []string{"en", "ja"}, rows); err != nil {
		t.Fatal(err)
	}
	first := b.String()
	if !strings.HasPrefix(first, "key,en,ja\na,") || strings.Index(first, "\nb,") < strings.Index(first, "\na,") {
		t.Fatalf("rows not sorted by key:\n%s", first)
	}
	locales, got, err := ImportCSV(strings.NewReader(first))
	if err != nil || got["a"]["ja"] != "エー" || got["a"]["en"] != rows["a"]["en"] {
		t.Fatal(err, got)
	}
	var again bytes.Buffer
	if err := ExportCSV(&again, locales, got); err != nil {
		t.Fatal(err)
	}
	if again.String() != first {
		t.Fatalf("round trip changed the CSV:\n%s\nwant:\n%s", again.String(), first)
	}
	if err := ValidatePlaceholders("Gold {n}", "Or {n}"); err != nil {
		t.Fatal(err)
	}
}

func TestImportCSVRefusesAmbiguousTables(t *testing.T) {
	for name, in := range map[string]string{
		"duplicate key":      "key,en\na,A\na,B\n",
		"empty key":          "key,en\n,A\n",
		"duplicate locale":   "key,en,en\na,A,B\n",
		"bad locale":         "key,zh_hans\na,A\n",
		"no locale":          "key\na\n",
		"header without key": "id,en\na,A\n",
	} {
		if _, _, err := ImportCSV(strings.NewReader(in)); err == nil {
			t.Errorf("%s: ImportCSV accepted %q", name, in)
		}
	}
}

func TestValidatePlaceholders(t *testing.T) {
	for _, c := range []struct {
		source, translated string
		ok                 bool
	}{
		{"Score: {score}", "Punkte: {score}", true},
		{"Score: {score}", "Punkte:", false},
		{"Score: {score}", "Punkte: {score} {bonus}", false},
		{"{a} and {a}", "{a}", false},
		{"Use {{braces}} for {name}", "{name} {{x}}", true},
	} {
		if err := ValidatePlaceholders(c.source, c.translated); (err == nil) != c.ok {
			t.Errorf("ValidatePlaceholders(%q, %q) = %v, want ok=%v", c.source, c.translated, err, c.ok)
		}
	}
}
