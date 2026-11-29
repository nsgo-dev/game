package l10n

import "testing"

func TestPseudoLocale(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Save {name}", "[SÅvË {name}]"},
		{"{count} items, {{literal}} and {unclosed", "[{count} ÏtËms, {{lÏtËrÅl}} Ånd {ÜnclÖsËd]"},
		{"Über {}", "[ÜbËr {}]"},
		{"line\none", "[lÏnË\nÖnË]"},
		{"", "[]"},
	} {
		if got := PseudoLocale(tc.in); got != tc.want {
			t.Errorf("PseudoLocale(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if err := ValidatePlaceholders("Hi {player}, {gold} gold", PseudoLocale("Hi {player}, {gold} gold")); err != nil {
		t.Fatalf("pseudolocalized text lost a placeholder: %v", err)
	}
}
