package l10n

import (
	"slices"
	"testing"
)

func TestReadingOrder(t *testing.T) {
	if got := ReadingOrder(3, true); !slices.Equal(got, []int{2, 1, 0}) {
		t.Fatalf("RTL order = %v", got)
	}
	if got := ReadingOrder(3, false); !slices.Equal(got, []int{0, 1, 2}) {
		t.Fatalf("LTR order = %v", got)
	}
	for _, n := range []int{0, -1} {
		if got := ReadingOrder(n, true); got != nil {
			t.Fatalf("ReadingOrder(%d) = %v, want nil", n, got)
		}
	}
}

func TestVisualRuneOrderMatchesVisualOrder(t *testing.T) {
	for _, tc := range []struct {
		line string
		dir  Direction
	}{
		{"abc", DirLTR},
		{"אבא abc", DirRTL},
		{"שלום (abc) 123", DirRTL},
		{"hello שָׁלוֹם world", DirLTR},
		{"", DirRTL},
	} {
		rs := []rune(tc.line)
		order := VisualRuneOrder(tc.line, tc.dir)
		if len(order) != len(rs) {
			t.Fatalf("VisualRuneOrder(%q) has %d entries, want %d", tc.line, len(order), len(rs))
		}
		seen := make([]bool, len(rs))
		got := make([]rune, len(rs))
		for p, i := range order {
			if seen[i] {
				t.Fatalf("VisualRuneOrder(%q) repeats index %d: %v", tc.line, i, order)
			}
			seen[i] = true
			got[p] = rs[i]
		}
		want := []rune(VisualOrder(tc.line, tc.dir))
		for p := range want {
			if got[p] != want[p] && got[p] != mirrorBracket(want[p]) {
				t.Fatalf("VisualRuneOrder(%q) = %q, VisualOrder = %q", tc.line, string(got), string(want))
			}
		}
	}
	if got, want := VisualRuneOrder("אבא", DirRTL), []int{2, 1, 0}; !slices.Equal(got, want) {
		t.Fatalf("VisualRuneOrder(RTL word) = %v, want %v", got, want)
	}
}
