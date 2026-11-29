package l10n

import (
	"slices"
	"testing"
)

func TestMirrorRectAndReadingOrder(t *testing.T) {
	if got := MirrorRect(100, 10, 20); got != 70 {
		t.Fatalf("MirrorRect=%v", got)
	}
	if got := ReadingOrder(3, true); !slices.Equal(got, []int{2, 1, 0}) {
		t.Fatalf("order=%v", got)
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
