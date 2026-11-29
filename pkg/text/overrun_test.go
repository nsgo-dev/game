package text

import (
	"reflect"
	"testing"
)

func TestEllipsizeAndBreakLines(t *testing.T) {
	if got := Ellipsize("abcdef", 4, OverrunEllipsis); got != "abc…" {
		t.Fatal(got)
	}
	lines := BreakLines("one two three", 8)
	if len(lines) != 2 || lines[0] != "one two" {
		t.Fatal(lines)
	}
}

func TestEllipsizeModes(t *testing.T) {
	cases := []struct {
		s    string
		max  int
		mode Overrun
		want string
	}{
		{"abcdef", 4, OverrunClip, "abcd"},
		{"abc", 4, OverrunClip, "abc"},
		{"日本語のテキスト", 3, OverrunClip, "日本語"},
		{"abcdef", 1, OverrunEllipsis, "…"},
		{"hello world foo", 13, OverrunWordEllipsis, "hello world…"},
		{"hello world foo", 12, OverrunWordEllipsis, "hello world…"},
		{"hello world foo", 11, OverrunWordEllipsis, "hello…"},
		{"hello  world", 9, OverrunWordEllipsis, "hello…"},
		{"helloworld", 6, OverrunWordEllipsis, "hello…"},
		{"hello world", 11, OverrunWordEllipsis, "hello world"},
		{"abc", 0, OverrunEllipsis, ""},
	}
	for _, c := range cases {
		if got := Ellipsize(c.s, c.max, c.mode); got != c.want {
			t.Errorf("Ellipsize(%q, %d, %d) = %q, want %q", c.s, c.max, c.mode, got, c.want)
		}
		if n := len([]rune(Ellipsize(c.s, c.max, c.mode))); n > c.max && c.max > 0 {
			t.Errorf("Ellipsize(%q, %d, %d) has %d runes, more than %d", c.s, c.max, c.mode, n, c.max)
		}
	}
}

func TestBreakLinesSplitsCJKWithoutSpaces(t *testing.T) {
	if got, want := BreakLines("日本語のテキスト", 3), []string{"日本語", "のテキ", "スト"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("BreakLines = %q, want %q", got, want)
	}
}
