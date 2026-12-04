package text

import (
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestArabicPresentationFormsDecomposeToTheirLetter(t *testing.T) {
	for letter, forms := range arabicPresentationForms {
		if forms[formIsolated] == 0 {
			t.Errorf("U+%04X has no isolated form", letter)
		}
		for k, f := range forms {
			if f == 0 {
				continue
			}
			if got, want := norm.NFKC.String(string(f)), norm.NFKC.String(string(letter)); got != want {
				t.Errorf("form %d of U+%04X is U+%04X, whose compatibility decomposition is %q, want %q", k, letter, f, got, want)
			}
		}
	}
	for alef, lig := range lamAlefLigatures {
		for _, f := range lig {
			if got, want := norm.NFKC.String(string(f)), string([]rune{arabicLam, alef}); got != want {
				t.Errorf("lam-alef ligature U+%04X decomposes to %q, want %q", f, got, want)
			}
		}
	}
}
