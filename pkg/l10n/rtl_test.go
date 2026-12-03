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

func TestBidiLevels(t *testing.T) {
	for _, tc := range []struct {
		line string
		dir  Direction
		want []uint8
	}{
		{"ab אב", DirLTR, []uint8{0, 0, 0, 1, 1}},
		// European digits after a Latin letter become L (W7), so the space between them joins the left-to-right run.
		{"אב ab 12", DirRTL, []uint8{1, 1, 1, 2, 2, 2, 2, 2}},
		// Arabic letters (AL) turn following European digits into Arabic numbers (W2), which still sit one level up.
		{"سلام 12", DirRTL, []uint8{1, 1, 1, 1, 1, 2, 2}},
		// Trailing white space takes the base level (L1).
		{"אב  ", DirLTR, []uint8{1, 1, 0, 0}},
		{"", DirRTL, []uint8{}},
	} {
		if got := BidiLevels(tc.line, tc.dir); !slices.Equal(got, tc.want) {
			t.Errorf("BidiLevels(%q, %v) = %v, want %v", tc.line, tc.dir, got, tc.want)
		}
	}
}

func TestReorderLevelsMatchesVisualRuneOrder(t *testing.T) {
	// Without nonspacing marks, which VisualRuneOrder keeps after their base, rule L2 over the rune levels gives the same order.
	for _, tc := range []struct {
		line string
		dir  Direction
	}{
		{"abc", DirLTR},
		{"אבא abc", DirRTL},
		{"שלום (abc) 123", DirRTL},
		{"hello שלום world 42", DirLTR},
		{"مرحبا 2026 abc", DirRTL},
	} {
		got := ReorderLevels(BidiLevels(tc.line, tc.dir))
		if want := VisualRuneOrder(tc.line, tc.dir); !slices.Equal(got, want) {
			t.Errorf("ReorderLevels(BidiLevels(%q)) = %v, VisualRuneOrder = %v", tc.line, got, want)
		}
	}
	if got := ReorderLevels(nil); got != nil {
		t.Fatalf("ReorderLevels(nil) = %v, want nil", got)
	}
	// Runs of uniform level reorder as items: an LTR number inside an RTL run inside an LTR line.
	if got, want := ReorderLevels([]uint8{0, 1, 2, 1, 0}), []int{0, 3, 2, 1, 4}; !slices.Equal(got, want) {
		t.Fatalf("ReorderLevels(runs) = %v, want %v", got, want)
	}
}
