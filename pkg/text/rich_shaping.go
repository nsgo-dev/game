package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/game/pkg/l10n"
	"github.com/nsgo-dev/nsgo/core"
)

// Platform rich text hands the platform whole runs to shape: on each wrapped line, the grapheme clusters that share a font and a bidirectional level, in logical order. The platform joins Arabic letters, forms Devanagari and Thai syllables and draws emoji sequences inside a run, and its direction marks keep a run's direction whatever the platform takes the paragraph's to be. Positions inside a run come from measuring its logical prefixes, so effects, the typewriter and link hit testing still have one placement per cluster.

const (
	leftToRightMark = "\u200E"
	rightToLeftMark = "\u200F"
	zeroWidthJoiner = "\u200D"
)

// platformRun is one stretch of a laid-out platform line that the platform shapes as a whole.
type platformRun struct {
	// x is the run's left edge relative to the layout's origin, and baselineY its line's baseline.
	x, baselineY float32
	width        float32
	font         core.Font
	// rtl is true at an odd bidirectional level: the logical start of the run is its right edge.
	rtl bool
	// marked wraps the drawn text in direction marks, on lines that mix directions.
	marked   bool
	clusters []platformCluster
}

// platformCluster is one grapheme cluster of a platformRun, in logical order.
type platformCluster struct {
	text  string
	index int
	style RichStyle
	// start and end are the advances of the run's logical prefixes before and through this cluster.
	start, end float32
	// placement is the cluster's index in RichLayout.Placements, or -1 for white space, which has none.
	placement int
}

// platformItem is one visual piece of a platform line: a run of glyph clusters or a single inline icon.
type platformItem struct {
	run   *platformRun
	icon  *indexedRichToken
	level uint8
	width float32
}

// shapePlatformLine splits one wrapped line, in logical order, into runs and inline icons, measures them and returns them in visual order from left to right. dir is the requested base direction; DirectionAuto takes the line's first strong character.
func shapePlatformLine(d *core.Drawing, line []indexedRichToken, dir RichDirection, baseFont core.Font, baseScale float32, iconAdvance func(RichToken) (float32, bool)) []platformItem {
	if len(line) == 0 {
		return nil
	}
	logical := string(richRunes(line))
	base := l10n.DirLTR
	switch dir {
	case DirectionRTL:
		base = l10n.DirRTL
	case DirectionAuto:
		base = l10n.TextDirection(logical)
	}
	levels := l10n.BidiLevels(logical, base)
	mixed := false
	for _, lvl := range levels {
		if lvl != 0 {
			mixed = true
			break
		}
	}

	var items []platformItem
	var cur *platformRun
	var curLevel uint8
	var buf strings.Builder
	pos := 0 // token offset of the cluster in line, which is its rune offset in logical
	for _, cl := range groupRichClusters(line) {
		lvl := levels[pos]
		pos += len(cl)
		tok := cl[0].token
		if tok.Kind == TokenIcon {
			cur = nil
			adv, ok := iconAdvance(tok)
			if !ok {
				continue
			}
			icon := cl[0]
			items = append(items, platformItem{icon: &icon, level: lvl, width: adv})
			continue
		}
		pf := resolveRichPlatformFont(baseFont, tok.Style, baseScale)
		if cur == nil || lvl != curLevel || !pf.Equal(cur.font) {
			cur = &platformRun{font: pf, rtl: lvl%2 == 1, marked: mixed}
			curLevel = lvl
			items = append(items, platformItem{run: cur, level: lvl})
		}
		buf.Reset()
		for _, it := range cl {
			buf.WriteRune(it.token.Rune)
		}
		cur.clusters = append(cur.clusters, platformCluster{text: buf.String(), index: cl[0].index, style: tok.Style, placement: -1})
	}

	for i := range items {
		if r := items[i].run; r != nil {
			measurePlatformRun(d, r)
			items[i].width = r.width
		}
	}
	levelsOfItems := make([]uint8, len(items))
	for i, it := range items {
		levelsOfItems[i] = it.level
	}
	order := l10n.ReorderLevels(levelsOfItems)
	visual := make([]platformItem, len(items))
	for p, i := range order {
		visual[p] = items[i]
	}
	return visual
}

// measurePlatformRun sets each cluster's prefix advances and the run's width by measuring the run's logical prefixes, so the platform's shaping and kerning across clusters count.
func measurePlatformRun(d *core.Drawing, r *platformRun) {
	if len(r.clusters) == 1 {
		w := d.MeasureText(r.clusters[0].text, r.font)
		r.clusters[0].end = w
		r.width = w
		return
	}
	var b strings.Builder
	var prev float32
	for i := range r.clusters {
		b.WriteString(r.clusters[i].text)
		w := d.MeasureText(b.String(), r.font)
		r.clusters[i].start = prev
		r.clusters[i].end = w
		prev = w
	}
	r.width = prev
}

// clusterX returns the left edge of cluster c of r relative to the run's left edge.
func (r *platformRun) clusterX(c platformCluster) float32 {
	if r.rtl {
		return r.width - c.end
	}
	return c.start
}

// spanText returns the text drawn for clusters [a, b) of r: their logical text, with a zero width joiner on a side where a cluster of r outside the span would join it, so a letter keeps its joined form while its neighbor is drawn apart (another color, an effect, or not yet revealed by a typewriter), and direction marks around it on lines that mix directions.
func (r *platformRun) spanText(a, b int) string {
	var sb strings.Builder
	if r.marked {
		sb.WriteString(r.mark())
	}
	if a > 0 && joiningCluster(r.clusters[a-1].text) && joiningCluster(r.clusters[a].text) {
		sb.WriteString(zeroWidthJoiner)
	}
	for i := a; i < b; i++ {
		sb.WriteString(r.clusters[i].text)
	}
	if b < len(r.clusters) && joiningCluster(r.clusters[b-1].text) && joiningCluster(r.clusters[b].text) {
		sb.WriteString(zeroWidthJoiner)
	}
	if r.marked {
		sb.WriteString(r.mark())
	}
	return sb.String()
}

func (r *platformRun) mark() string {
	if r.rtl {
		return rightToLeftMark
	}
	return leftToRightMark
}

// joiningCluster reports whether a cluster's base character is a letter of a script whose letters join their neighbors: Arabic, Syriac, N'Ko, Mongolian, Mandaic and Adlam.
func joiningCluster(cluster string) bool {
	r, _ := utf8.DecodeRuneInString(cluster)
	return unicode.IsLetter(r) && unicode.In(r, unicode.Arabic, unicode.Syriac, unicode.Nko, unicode.Mongolian, unicode.Mandaic, unicode.Adlam)
}
