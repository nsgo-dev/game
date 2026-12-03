package text_test

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/text"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	lrm = "\u200E"
	rlm = "\u200F"
	zwj = "\u200D"
)

// Without a platform text engine, core.Drawing measures every rune 0.6 of the font size wide: 6 points at size 10.
var shapingStyle = text.PlatformStyle{Font: core.Font{Size: 10}}

type drawnText struct {
	Text string
	X, Y float32
}

func fillTexts(d *core.Drawing) []drawnText {
	var out []drawnText
	for _, op := range d.Ops {
		if op.Kind == core.DrawFillText {
			out = append(out, drawnText{op.Text, op.X, op.Y})
		}
	}
	return out
}

func nearPt(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func TestRichPlatformShapesArabicRunWhole(t *testing.T) {
	const s = "مرحبا بك"
	d := &core.Drawing{}
	text.DrawRichPlatform(d, text.ParseRich(s), core.Point{}, shapingStyle, text.RichOptions{})
	got := fillTexts(d)
	if len(got) != 1 || got[0].Text != rlm+s+rlm || !nearPt(got[0].X, 0) {
		t.Fatalf("FillText = %+v, want the whole line once in logical order between right-to-left marks", got)
	}

	layout := text.LayoutRichPlatform(&core.Drawing{}, text.ParseRich(s), shapingStyle, text.RichOptions{})
	if len(layout.Placements) != 7 {
		t.Fatalf("placements = %d, want 7 (one per letter, none for the space)", len(layout.Placements))
	}
	first, last := layout.Placements[0], layout.Placements[len(layout.Placements)-1]
	if first.Text != "ك" || first.Index != 7 || !nearPt(first.X, 0) {
		t.Fatalf("leftmost placement = %q index %d at %v, want the logical last letter at 0", first.Text, first.Index, first.X)
	}
	if last.Text != "م" || last.Index != 0 || !nearPt(last.X, 42) || !nearPt(last.W, 6) {
		t.Fatalf("rightmost placement = %q index %d at %v width %v, want the logical first letter at 42", last.Text, last.Index, last.X, last.W)
	}
	for i := 1; i < len(layout.Placements); i++ {
		if layout.Placements[i].X <= layout.Placements[i-1].X {
			t.Fatalf("placements are not left to right: %+v", layout.Placements)
		}
	}
}

func TestRichPlatformOrdersHebrewWithNumbersAndLatin(t *testing.T) {
	d := &core.Drawing{}
	text.DrawRichPlatform(d, text.ParseRich("abc שלום 123 def"), core.Point{}, shapingStyle, text.RichOptions{Direction: text.DirectionLTR})
	// The right-to-left stretch "שלום 123" draws with the number on its left; each run keeps its logical text.
	want := []drawnText{
		{lrm + "abc " + lrm, 0, 0},
		{lrm + "123" + lrm, 24, 0},
		{rlm + "שלום " + rlm, 42, 0},
		{lrm + " def" + lrm, 72, 0},
	}
	got := fillTexts(d)
	if len(got) != len(want) {
		t.Fatalf("FillText = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Text != want[i].Text || !nearPt(got[i].X, want[i].X) {
			t.Fatalf("FillText[%d] = %+v, want %q at %v (all: %+v)", i, got[i], want[i].Text, want[i].X, got)
		}
	}
}

func TestRichPlatformLeftToRightLineHasNoMarks(t *testing.T) {
	d := &core.Drawing{}
	text.DrawRichPlatform(d, text.ParseRich("Hello world"), core.Point{}, shapingStyle, text.RichOptions{})
	if got := fillTexts(d); len(got) != 1 || got[0].Text != "Hello world" {
		t.Fatalf("FillText = %+v, want one plain span", got)
	}
}

func TestRichPlatformWaveKeepsClustersWhole(t *testing.T) {
	for _, s := range []string{"नमस्ते", "👩\u200D💻👍🏽🇯🇵"} {
		d := &core.Drawing{}
		rt := text.ParseRich("[wave]" + s + "[/wave]")
		text.DrawRichPlatform(d, rt, core.Point{}, shapingStyle, text.RichOptions{Elapsed: 0.3})
		var got []string
		for _, op := range fillTexts(d) {
			got = append(got, op.Text)
		}
		if want := text.GraphemeClusters(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: per-cluster FillText = %q, want the grapheme clusters %q", s, got, want)
		}
		layout := text.LayoutRichPlatform(&core.Drawing{}, rt, shapingStyle, text.RichOptions{})
		if len(layout.Placements) != len(got) || layout.TotalUnits != len(got) {
			t.Fatalf("%q: %d placements and %d units, want one per cluster (%d)", s, len(layout.Placements), layout.TotalUnits, len(got))
		}
		for i, p := range layout.Placements {
			if p.Text != got[i] || p.Index != i {
				t.Fatalf("%q: placement %d = %q index %d, want %q index %d", s, i, p.Text, p.Index, got[i], i)
			}
		}
	}
}

func TestRichPlatformArabicEffectsKeepJoinedForms(t *testing.T) {
	d := &core.Drawing{}
	text.DrawRichPlatform(d, text.ParseRich("[wave]سلام[/wave]"), core.Point{}, shapingStyle, text.RichOptions{})
	// Alef joins only the letter before it, so meem after it stays in its isolated form and takes no joiner.
	want := []string{rlm + "س" + zwj + rlm, rlm + zwj + "ل" + zwj + rlm, rlm + zwj + "ا" + rlm, rlm + "م" + rlm}
	got := fillTexts(d)
	if len(got) != len(want) {
		t.Fatalf("FillText = %+v, want %q", got, want)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("FillText[%d] = %q, want %q", i, got[i].Text, want[i])
		}
		if i > 0 && got[i].X >= got[i-1].X {
			t.Fatalf("logical clusters do not run right to left: %+v", got)
		}
	}

	d = &core.Drawing{}
	text.DrawRichPlatform(d, text.ParseRich("[color=#ff0000]س[/color]لام"), core.Point{}, shapingStyle, text.RichOptions{})
	got = fillTexts(d)
	if len(got) != 2 || got[0].Text != rlm+"س"+zwj+rlm || got[1].Text != rlm+zwj+"لام"+rlm {
		t.Fatalf("FillText across a color change = %+v, want two spans joined by zero width joiners", got)
	}
	if !nearPt(got[0].X, 18) || !nearPt(got[1].X, 0) {
		t.Fatalf("spans at %v and %v, want the logical first letter rightmost at 18 and the rest at 0", got[0].X, got[1].X)
	}

	// Neither a right-joining letter (dal) before a boundary nor a non-joining one (hamza) on either side of it takes a joiner.
	for _, c := range []struct{ markup, first, second string }{
		{"[color=#ff0000]بد[/color]ب", "بد", "ب"},
		{"[color=#ff0000]ب[/color]ءب", "ب", "ءب"},
		{"[color=#ff0000]بء[/color]ب", "بء", "ب"},
	} {
		d = &core.Drawing{}
		text.DrawRichPlatform(d, text.ParseRich(c.markup), core.Point{}, shapingStyle, text.RichOptions{})
		got = fillTexts(d)
		if len(got) != 2 || got[0].Text != rlm+c.first+rlm || got[1].Text != rlm+c.second+rlm {
			t.Fatalf("FillText for %q = %+v, want %q and %q with no joiners", c.markup, got, c.first, c.second)
		}
	}
}

func TestRichPlatformTypewriterRevealsRightToLeftFromTheRight(t *testing.T) {
	tw := text.NewTypewriterString("שלום", 10)
	tw.Update(0.11)
	tw.Update(0.11)
	d := &core.Drawing{}
	tw.DrawPlatform(d, core.Point{X: 100}, shapingStyle, text.RichOptions{})
	got := fillTexts(d)
	if len(got) != 1 || got[0].Text != rlm+"של"+rlm || !nearPt(got[0].X, 112) {
		t.Fatalf("FillText = %+v, want the first two letters at the run's right end (112)", got)
	}

	// A revealed Arabic letter keeps the form that joins the next, still hidden one.
	tw = text.NewTypewriterString("سلام", 10)
	tw.Update(0.11)
	tw.Update(0.11)
	d = &core.Drawing{}
	tw.DrawPlatform(d, core.Point{}, shapingStyle, text.RichOptions{})
	if got := fillTexts(d); len(got) != 1 || got[0].Text != rlm+"سل"+zwj+rlm {
		t.Fatalf("FillText = %+v, want the revealed prefix with a trailing joiner", got)
	}

	tw = text.NewTypewriterString("👩\u200D💻👍🏽", 10)
	tw.Update(0.11)
	d = &core.Drawing{}
	tw.DrawPlatform(d, core.Point{}, shapingStyle, text.RichOptions{})
	if got := fillTexts(d); len(got) != 1 || got[0].Text != "👩\u200D💻" {
		t.Fatalf("FillText = %+v, want the whole first emoji sequence", got)
	}
}

func TestRichPlatformMultiLineRightToLeftKeepsLineOrder(t *testing.T) {
	d := &core.Drawing{}
	style := shapingStyle
	style.MaxWidth = 24
	text.DrawRichPlatform(d, text.ParseRich("אבג דהו"), core.Point{}, style, text.RichOptions{})
	got := fillTexts(d)
	if len(got) != 2 || !strings.Contains(got[0].Text, "אבג") || !strings.Contains(got[1].Text, "דהו") || got[1].Y <= got[0].Y {
		t.Fatalf("FillText = %+v, want the logical first word on the first line", got)
	}
}
