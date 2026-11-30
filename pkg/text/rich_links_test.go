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

func TestParseRichAndParseRichLinksAgreeOnOffsets(t *testing.T) {
	type span struct{ id, text string }
	cases := []struct {
		src   string
		plain string
		want  []span
	}{
		{
			src:   "Deals [color=#ff6040]42[/color] fire damage and applies [link=status.burn][b]Burn[/b][/link]. [icon=coin] 3",
			plain: "Deals 42 fire damage and applies Burn.  3",
			want:  []span{{"status.burn", "Burn"}},
		},
		{
			src:   "[wave][link=a]α[/link][/wave] [[x] [pause=0.5][size=2][link=b]β [i]γ[/i][/link][/size] [LINK=c]δ[/Link]",
			plain: "α [x] β γ δ",
			want:  []span{{"a", "α"}, {"b", "β γ"}, {"c", "δ"}},
		},
		{
			// A link that closes across another tag is mismatched, so ParseRich keeps both tags as text and no link is reported.
			src:   "x [link=a][b]y[/link][/b] [link=ok]z[/link]",
			plain: "x [link=a]y[/link] z",
			want:  []span{{"ok", "z"}},
		},
		{
			src:   "[colr=red]typo[/colr] [link=]bad[/link] [link=u]unclosed",
			plain: "[colr=red]typo[/colr] [link=]bad[/link] [link=u]unclosed",
		},
		{
			src:   "[link=outer]a[link=inner]b[/link]c[/link] [color=gold][link=ok]✓[/link][/color]",
			plain: "abc ✓",
			want:  []span{{"ok", "✓"}},
		},
	}
	for _, tc := range cases {
		rt := ParseRich(tc.src)
		plain := []rune(rt.PlainText())
		if string(plain) != tc.plain {
			t.Errorf("ParseRich(%q).PlainText() = %q, want %q", tc.src, string(plain), tc.plain)
			continue
		}
		links := ParseRichLinks(tc.src)
		if len(links) != len(rt.Links) {
			t.Errorf("%q: ParseRichLinks = %+v, ParseRich links = %+v", tc.src, links, rt.Links)
			continue
		}
		if len(links) != len(tc.want) {
			t.Errorf("%q: links = %+v, want %d", tc.src, links, len(tc.want))
			continue
		}
		for i, l := range links {
			if l != rt.Links[i] {
				t.Errorf("%q: link %d: ParseRichLinks %+v, ParseRich %+v", tc.src, i, l, rt.Links[i])
			}
			if l.ID != tc.want[i].id || l.Start < 0 || l.End > len(plain) || l.Start > l.End || string(plain[l.Start:l.End]) != tc.want[i].text {
				t.Errorf("%q: link %d = %+v covers %q in %q, want %s over %q", tc.src, i, l, string(plain[max(0, min(l.Start, len(plain))):max(0, min(l.End, len(plain)))]), string(plain), tc.want[i].id, tc.want[i].text)
			}
		}
	}
}
