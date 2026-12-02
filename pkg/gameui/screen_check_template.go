package gameui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/game/pkg/l10n"
)

const (
	// DefaultPlaceholderSample is the default fixed-width sample text substituted for
	// an unsampled {placeholder} (or inline plural # count) when CheckScreen measures
	// localized text templates and ScreenCheckOptions.PlaceholderSample is empty.
	DefaultPlaceholderSample = "WWWWWW"

	maxTemplateDepth         = 32
	maxTemplateRefDepth      = 16
	maxTemplateRefExpansions = 1024
)

type expandedPlaceholder struct {
	name      string
	value     string
	isDefault bool
}

type expandedTemplate struct {
	text         string
	placeholders []expandedPlaceholder
}

type templateExpander struct {
	samples   map[string]string
	fallback  string
	textMap   map[string]string
	pluralMap map[string]l10n.PluralForms
	fontSize  float32
}

type templateExpandState struct {
	refStack      []string
	refExpansions int
}

func newTemplateExpander(
	samples map[string]string,
	placeholderSample string,
	textMap map[string]string,
	pluralMap map[string]l10n.PluralForms,
	fontSize float32,
) *templateExpander {
	fallback := placeholderSample
	if fallback == "" {
		fallback = DefaultPlaceholderSample
	}
	if fontSize <= 0 {
		fontSize = DefaultScreenFontSize
	}
	return &templateExpander{
		samples:   samples,
		fallback:  fallback,
		textMap:   textMap,
		pluralMap: pluralMap,
		fontSize:  fontSize,
	}
}

func (e *templateExpander) resolveSample(key, name string) (value string, isDefault bool) {
	if len(e.samples) > 0 {
		if key != "" {
			if v, ok := e.samples[key+"."+name]; ok {
				return v, false
			}
		}
		if v, ok := e.samples[name]; ok {
			return v, false
		}
	}
	return e.fallback, true
}

func (e *templateExpander) expand(key, tmpl string) expandedTemplate {
	if !strings.ContainsAny(tmpl, "{}") {
		return expandedTemplate{text: tmpl}
	}
	state := &templateExpandState{}
	res, _, _ := e.expandParts(key, tmpl, 0, false, "", 0, state)
	return res
}

func (e *templateExpander) expandPluralForms(key string, pf l10n.PluralForms) expandedTemplate {
	return e.expandPluralFormsWithState(key, pf, &templateExpandState{})
}

func (e *templateExpander) expandPluralFormsWithState(key string, pf l10n.PluralForms, state *templateExpandState) expandedTemplate {
	var best expandedTemplate
	var bestW float32 = -1
	for _, form := range []string{pf.Other, pf.Many, pf.Few, pf.Two, pf.One, pf.Zero} {
		if form == "" {
			continue
		}
		var exp expandedTemplate
		if !strings.ContainsAny(form, "{}") {
			exp = expandedTemplate{text: form}
		} else {
			exp, _, _ = e.expandParts(key, form, 0, false, "", 0, state)
		}
		w, _ := MeasureScreenText(exp.text, e.fontSize)
		if w > bestW {
			bestW = w
			best = exp
		}
	}
	return best
}

func (e *templateExpander) expandParts(
	key, src string,
	pos int,
	inBranch bool,
	pluralVar string,
	depth int,
	state *templateExpandState,
) (expandedTemplate, int, bool) {
	var out strings.Builder
	var phs []expandedPlaceholder

	for pos < len(src) {
		switch src[pos] {
		case '{':
			if !inBranch && pos+1 < len(src) && src[pos+1] == '{' {
				out.WriteByte('{')
				pos += 2
				continue
			}
			part, nextPos, ok := e.parseBraceExpr(key, src, pos, pluralVar, depth, state)
			if ok {
				out.WriteString(part.text)
				phs = appendPlaceholders(phs, part.placeholders...)
				pos = nextPos
				continue
			}
			// Preserve malformed/non-template braces verbatim rather than failing layout checks.
			out.WriteByte('{')
			pos++

		case '}':
			if inBranch {
				return expandedTemplate{text: out.String(), placeholders: phs}, pos + 1, true
			}
			if pos+1 < len(src) && src[pos+1] == '}' {
				out.WriteByte('}')
				pos += 2
				continue
			}
			out.WriteByte('}')
			pos++

		case '#':
			if pluralVar != "" {
				val, isDef := e.resolveSample(key, pluralVar)
				out.WriteString(val)
				phs = appendPlaceholders(phs, expandedPlaceholder{
					name:      pluralVar,
					value:     val,
					isDefault: isDef,
				})
				pos++
				continue
			}
			out.WriteByte('#')
			pos++

		default:
			if src[pos] < utf8.RuneSelf {
				out.WriteByte(src[pos])
				pos++
			} else {
				_, size := utf8.DecodeRuneInString(src[pos:])
				out.WriteString(src[pos : pos+size])
				pos += size
			}
		}
	}

	if inBranch {
		return expandedTemplate{}, pos, false
	}
	return expandedTemplate{text: out.String(), placeholders: phs}, pos, true
}

func (e *templateExpander) parseBraceExpr(
	key, src string,
	openPos int,
	pluralVar string,
	depth int,
	state *templateExpandState,
) (expandedTemplate, int, bool) {
	pos := openPos + 1 // skip '{'
	if pos >= len(src) {
		return expandedTemplate{}, openPos, false
	}
	if src[pos] == '}' {
		return expandedTemplate{text: "{}"}, pos + 1, true
	}
	if src[pos] == '{' {
		return expandedTemplate{}, openPos, false
	}

	// Same-locale key reference: {@other.key}
	if src[pos] == '@' {
		return e.parseKeyRef(src, openPos, state)
	}

	pos = skipTemplateSpace(src, pos)
	if pos >= len(src) {
		return expandedTemplate{}, openPos, false
	}
	if src[pos] == '}' {
		return expandedTemplate{text: src[openPos : pos+1]}, pos + 1, true
	}

	name, pos := readTemplateToken(src, pos)
	if name == "" || strings.HasPrefix(name, "@") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return expandedTemplate{}, openPos, false
	}

	pos = skipTemplateSpace(src, pos)
	if pos >= len(src) {
		return expandedTemplate{}, openPos, false
	}

	switch src[pos] {
	case '}':
		val, isDef := e.resolveSample(key, name)
		return expandedTemplate{
			text: val,
			placeholders: []expandedPlaceholder{{
				name:      name,
				value:     val,
				isDefault: isDef,
			}},
		}, pos + 1, true

	case ',':
		pos++
	default:
		return expandedTemplate{}, openPos, false
	}

	pos = skipTemplateSpace(src, pos)
	if pos >= len(src) {
		return expandedTemplate{}, openPos, false
	}
	style, pos := readTemplateToken(src, pos)
	if style == "" {
		return expandedTemplate{}, openPos, false
	}

	switch style {
	case "plural":
		pos = skipTemplateSpace(src, pos)
		if pos >= len(src) || src[pos] != ',' {
			return expandedTemplate{}, openPos, false
		}
		return e.parsePluralBody(key, src, pos+1, name, depth, state)

	case "select":
		pos = skipTemplateSpace(src, pos)
		if pos >= len(src) || src[pos] != ',' {
			return expandedTemplate{}, openPos, false
		}
		return e.parseSelectBody(key, src, pos+1, pluralVar, depth, state)

	case "number", "integer", "percent", "compact", "list", "duration":
		pos = skipTemplateSpace(src, pos)
		if pos >= len(src) {
			return expandedTemplate{}, openPos, false
		}
		if src[pos] == '}' {
			val, isDef := e.resolveSample(key, name)
			return expandedTemplate{
				text: val,
				placeholders: []expandedPlaceholder{{
					name:      name,
					value:     val,
					isDefault: isDef,
				}},
			}, pos + 1, true
		}
		if src[pos] != ',' {
			return expandedTemplate{}, openPos, false
		}
		pos++
		optStart := pos
		for pos < len(src) {
			ch := src[pos]
			if ch == '}' {
				if strings.TrimSpace(src[optStart:pos]) == "" {
					return expandedTemplate{}, openPos, false
				}
				val, isDef := e.resolveSample(key, name)
				return expandedTemplate{
					text: val,
					placeholders: []expandedPlaceholder{{
						name:      name,
						value:     val,
						isDefault: isDef,
					}},
				}, pos + 1, true
			}
			if ch == ',' || ch == '{' || ch == '\n' || ch == '\r' {
				return expandedTemplate{}, openPos, false
			}
			_, size := utf8.DecodeRuneInString(src[pos:])
			pos += size
		}
		return expandedTemplate{}, openPos, false

	default:
		return expandedTemplate{}, openPos, false
	}
}

func (e *templateExpander) parseKeyRef(src string, openPos int, state *templateExpandState) (expandedTemplate, int, bool) {
	pos := openPos + 2 // skip "{@"
	keyStart := pos
	for pos < len(src) {
		ch := src[pos]
		if ch == '}' {
			target := src[keyStart:pos]
			endPos := pos + 1
			if target == "" || strings.TrimSpace(target) != target || strings.IndexFunc(target, unicode.IsControl) >= 0 {
				return expandedTemplate{}, openPos, false
			}
			if exp, ok := e.expandKeyRef(target, state); ok {
				return exp, endPos, true
			}
			return expandedTemplate{text: src[openPos:endPos]}, endPos, true
		}
		if ch == '{' || ch == ',' || ch == '\n' || ch == '\r' {
			return expandedTemplate{}, openPos, false
		}
		_, size := utf8.DecodeRuneInString(src[pos:])
		pos += size
	}
	return expandedTemplate{}, openPos, false
}

func (e *templateExpander) expandKeyRef(target string, state *templateExpandState) (expandedTemplate, bool) {
	if len(state.refStack) >= maxTemplateRefDepth ||
		state.refExpansions >= maxTemplateRefExpansions ||
		slices.Contains(state.refStack, target) {
		return expandedTemplate{}, false
	}
	if v, ok := e.textMap[target]; ok {
		state.refExpansions++
		state.refStack = append(state.refStack, target)
		var exp expandedTemplate
		if !strings.ContainsAny(v, "{}") {
			exp = expandedTemplate{text: v}
		} else {
			exp, _, _ = e.expandParts(target, v, 0, false, "", 0, state)
		}
		state.refStack = state.refStack[:len(state.refStack)-1]
		return exp, true
	}
	if pf, ok := e.pluralMap[target]; ok {
		state.refExpansions++
		state.refStack = append(state.refStack, target)
		exp := e.expandPluralFormsWithState(target, pf, state)
		state.refStack = state.refStack[:len(state.refStack)-1]
		return exp, true
	}
	return expandedTemplate{}, false
}

func (e *templateExpander) parsePluralBody(
	key, src string,
	pos int,
	name string,
	depth int,
	state *templateExpandState,
) (expandedTemplate, int, bool) {
	if depth >= maxTemplateDepth {
		return expandedTemplate{}, pos, false
	}
	pos = skipTemplateSpace(src, pos)
	if strings.HasPrefix(src[pos:], "offset:") {
		tok, nextPos := readTemplateToken(src, pos)
		numStr := strings.TrimPrefix(tok, "offset:")
		if !isASCIIUnsignedDigits(numStr) {
			return expandedTemplate{}, pos, false
		}
		pos = skipTemplateSpace(src, nextPos)
	}

	seen := make(map[string]bool)
	hasOther := false
	var best expandedTemplate
	var bestW float32 = -1

	for {
		pos = skipTemplateSpace(src, pos)
		if pos >= len(src) {
			return expandedTemplate{}, pos, false
		}
		if src[pos] == '}' {
			pos++
			break
		}
		sel, nextPos := readTemplateToken(src, pos)
		if sel == "" {
			return expandedTemplate{}, pos, false
		}
		if strings.HasPrefix(sel, "=") {
			if !isASCIIUnsignedDigits(sel[1:]) {
				return expandedTemplate{}, pos, false
			}
		} else {
			switch sel {
			case "zero", "one", "two", "few", "many", "other":
				if sel == "other" {
					hasOther = true
				}
			default:
				return expandedTemplate{}, pos, false
			}
		}
		if seen[sel] {
			return expandedTemplate{}, pos, false
		}
		seen[sel] = true

		pos = skipTemplateSpace(src, nextPos)
		if pos >= len(src) || src[pos] != '{' {
			return expandedTemplate{}, pos, false
		}
		br, afterBranch, ok := e.expandParts(key, src, pos+1, true, name, depth+1, state)
		if !ok {
			return expandedTemplate{}, pos, false
		}
		pos = afterBranch

		w, _ := MeasureScreenText(br.text, e.fontSize)
		if w > bestW {
			bestW = w
			best = br
		}
	}

	if !hasOther {
		return expandedTemplate{}, pos, false
	}
	return best, pos, true
}

func (e *templateExpander) parseSelectBody(
	key, src string,
	pos int,
	pluralVar string,
	depth int,
	state *templateExpandState,
) (expandedTemplate, int, bool) {
	if depth >= maxTemplateDepth {
		return expandedTemplate{}, pos, false
	}

	seen := make(map[string]bool)
	hasOther := false
	var best expandedTemplate
	var bestW float32 = -1

	for {
		pos = skipTemplateSpace(src, pos)
		if pos >= len(src) {
			return expandedTemplate{}, pos, false
		}
		if src[pos] == '}' {
			pos++
			break
		}
		sel, nextPos := readTemplateToken(src, pos)
		if sel == "" || strings.IndexFunc(sel, unicode.IsControl) >= 0 || seen[sel] {
			return expandedTemplate{}, pos, false
		}
		seen[sel] = true
		if sel == "other" {
			hasOther = true
		}

		pos = skipTemplateSpace(src, nextPos)
		if pos >= len(src) || src[pos] != '{' {
			return expandedTemplate{}, pos, false
		}
		br, afterBranch, ok := e.expandParts(key, src, pos+1, true, pluralVar, depth+1, state)
		if !ok {
			return expandedTemplate{}, pos, false
		}
		pos = afterBranch

		w, _ := MeasureScreenText(br.text, e.fontSize)
		if w > bestW {
			bestW = w
			best = br
		}
	}

	if !hasOther {
		return expandedTemplate{}, pos, false
	}
	return best, pos, true
}

func skipTemplateSpace(src string, pos int) int {
	for pos < len(src) {
		switch src[pos] {
		case ' ', '\t', '\n', '\r':
			pos++
		default:
			return pos
		}
	}
	return pos
}

func readTemplateToken(src string, pos int) (string, int) {
	start := pos
	for pos < len(src) {
		ch := src[pos]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '{' || ch == '}' || ch == ',' {
			break
		}
		if ch < utf8.RuneSelf {
			pos++
		} else {
			_, size := utf8.DecodeRuneInString(src[pos:])
			pos += size
		}
	}
	return src[start:pos], pos
}

func isASCIIUnsignedDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func appendPlaceholders(dst []expandedPlaceholder, src ...expandedPlaceholder) []expandedPlaceholder {
	for _, p := range src {
		dup := false
		for _, existing := range dst {
			if existing.name == p.name && existing.value == p.value && existing.isDefault == p.isDefault {
				dup = true
				break
			}
		}
		if !dup {
			dst = append(dst, p)
		}
	}
	return dst
}

func formatExpandedPlaceholders(phs []expandedPlaceholder) string {
	var b strings.Builder
	if len(phs) == 1 {
		b.WriteString("placeholder ")
	} else {
		b.WriteString("placeholders ")
	}
	for i, p := range phs {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "{%s}=%q", p.name, p.value)
		if p.isDefault {
			b.WriteString(" (default)")
		}
	}
	return b.String()
}
