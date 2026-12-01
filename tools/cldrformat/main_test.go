package main

import (
	"testing"
)

func TestParseCompactPattern(t *testing.T) {
	cases := []struct {
		exp     int
		raw     string
		wantDiv float64
		wantPre string
		wantSuf string
	}{
		{3, "0K", 1e3, "", "K"},
		{4, "00K", 1e3, "", "K"},
		{4, "0万", 1e4, "", "万"},
		{6, "0\u00a0Mio'.'", 1e6, "", "\u00a0Mio."},
		{3, "0", 0, "", ""},
		{5, "0\u00a0लाख", 1e5, "", "\u00a0लाख"},
	}
	for _, tc := range cases {
		div, affix, err := parseCompactPattern(tc.exp, tc.raw)
		if err != nil {
			t.Fatalf("parseCompactPattern(%d, %q): %v", tc.exp, tc.raw, err)
		}
		if div != tc.wantDiv || affix.Prefix != tc.wantPre || affix.Suffix != tc.wantSuf {
			t.Errorf("parseCompactPattern(%d, %q) = (%v, %+v), want (%v, {%q %q})",
				tc.exp, tc.raw, div, affix, tc.wantDiv, tc.wantPre, tc.wantSuf)
		}
	}
}

func TestPowerOfTen(t *testing.T) {
	if exp, ok := powerOfTen("1000"); !ok || exp != 3 {
		t.Fatalf("powerOfTen(1000) = (%d, %v), want (3, true)", exp, ok)
	}
	if exp, ok := powerOfTen("1000000"); !ok || exp != 6 {
		t.Fatalf("powerOfTen(1000000) = (%d, %v), want (6, true)", exp, ok)
	}
	if _, ok := powerOfTen("2000"); ok {
		t.Fatal("powerOfTen(2000) accepted non-power-of-10")
	}
}
