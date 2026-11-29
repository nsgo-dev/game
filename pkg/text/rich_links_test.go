package text

import "testing"

func TestParseRichLinks(t *testing.T) {
	got := ParseRichLinks("See [link=codex.burn]Burn[/link] now")
	if len(got) != 1 || got[0].ID != "codex.burn" || got[0].Start != 4 || got[0].End != 8 {
		t.Fatalf("%+v", got)
	}
}

func TestParseRichLinksUsesRenderedPlainTextOffsets(t *testing.T) {
	got := ParseRichLinks("[b]See[/b] [color=gold][link=火]燃🔥[/link][/color] [[ok]] [icon=coin]")
	if len(got) != 1 {
		t.Fatalf("got %d links, want one: %+v", len(got), got)
	}
	if got[0] != (RichLink{ID: "火", Start: 4, End: 6}) {
		t.Fatalf("link = %+v, want ID 火 and rendered offsets 4..6", got[0])
	}
}

func TestParseRichLinksRejectsNestedLinks(t *testing.T) {
	got := ParseRichLinks("before [link=outer]a[link=inner]b[/link]c[/link] after [link=ok]✓[/link]")
	if len(got) != 1 {
		t.Fatalf("got %d links, want only the non-nested link: %+v", len(got), got)
	}
	if got[0] != (RichLink{ID: "ok", Start: 17, End: 18}) {
		t.Fatalf("link = %+v, want ID ok and rendered offsets 17..18", got[0])
	}
}

func TestParseRichLinksTreatsAnUnclosedBracketAsText(t *testing.T) {
	src := "a [b [link=x]X[/link]"
	got := ParseRichLinks(src)
	if len(got) != 1 || got[0] != (RichLink{ID: "x", Start: 5, End: 6}) {
		t.Fatalf("links = %+v, want x at 5..6", got)
	}
	if plain := []rune(ParseRich("a [b X").PlainText()); string(plain[5:6]) != "X" {
		t.Fatalf("plain text %q does not have the link text at 5", string(plain))
	}
}
