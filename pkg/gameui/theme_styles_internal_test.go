package gameui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func styledTestTheme() (Theme, map[string]*StyleBox) {
	boxes := map[string]*StyleBox{
		"normal":   {Fill: core.RGB(0x2b3a2e)},
		"hover":    {Fill: core.RGB(0x36493a)},
		"pressed":  {Fill: core.RGB(0x1f2a21)},
		"danger":   {Fill: core.RGB(0x7a2b2b)},
		"focus":    {BorderColor: core.RGB(0xfbbf24), BorderWidth: core.All(2)},
		"panel":    {Fill: core.RGB(0x101810)},
		"alt":      {Fill: core.RGB(0x404080)},
		"altPanel": {Fill: core.RGB(0x202040)},
	}
	th := DefaultTheme()
	th.Styles = map[string]WidgetStyle{
		StyleTypeButton: {
			Normal:   StateStyle{Box: boxes["normal"], TextColor: core.RGB(0xe8f0e0)},
			Hover:    StateStyle{Box: boxes["hover"]},
			Disabled: StateStyle{TextColor: core.RGB(0x7a857a)},
			Focus:    StateStyle{Box: boxes["focus"]},
			Font:     core.Font{Family: "Forest Sans", Size: 18},
		},
		StyleTypeLabel:  {Normal: StateStyle{TextColor: core.RGB(0xe8f0e0)}},
		StyleTypePanel:  {Normal: StateStyle{Box: boxes["panel"]}},
		"danger_button": {Base: StyleTypeButton, Normal: StateStyle{Box: boxes["danger"]}, Pressed: StateStyle{Offset: core.Point{Y: 1}}},
		"title":         {Base: StyleTypeLabel, Font: core.Font{Size: 32, Weight: core.FontWeightBold}},
		"warning_title": {Base: "title", Normal: StateStyle{TextColor: core.RGB(0xfbbf24)}, Font: core.Font{Italic: true}},
		"loop_a":        {Base: "loop_b", Normal: StateStyle{TextColor: core.RGB(0x010101)}},
		"loop_b":        {Base: "loop_a"},
	}
	return th, boxes
}

func TestWidgetStyleResolution(t *testing.T) {
	th, boxes := styledTestTheme()
	for _, tc := range []struct {
		name          string
		typ, vari     string
		state         WidgetState
		box           *StyleBox
		text          core.Color
		offset        core.Point
		focus         *StyleBox
		wantNoStyling bool
	}{
		{name: "TypeNormal", typ: StyleTypeButton, box: boxes["normal"], text: core.RGB(0xe8f0e0)},
		{name: "HoverFallsBackToNormalForText", typ: StyleTypeButton, state: WidgetState{Hovered: true}, box: boxes["hover"], text: core.RGB(0xe8f0e0)},
		{name: "PressedFallsBackToHover", typ: StyleTypeButton, state: WidgetState{Pressed: true, Hovered: true}, box: boxes["hover"], text: core.RGB(0xe8f0e0)},
		{name: "DisabledFallsBackToNormalBox", typ: StyleTypeButton, state: WidgetState{Disabled: true}, box: boxes["normal"], text: core.RGB(0x7a857a)},
		{name: "FocusOverlay", typ: StyleTypeButton, state: WidgetState{Focused: true}, box: boxes["normal"], text: core.RGB(0xe8f0e0), focus: boxes["focus"]},
		{name: "NoFocusOverlayWhenDisabled", typ: StyleTypeButton, state: WidgetState{Focused: true, Disabled: true}, box: boxes["normal"], text: core.RGB(0x7a857a)},
		{name: "VariationOverBase", typ: StyleTypeButton, vari: "danger_button", box: boxes["danger"], text: core.RGB(0xe8f0e0)},
		{name: "BaseStateBeforeVariationFallback", typ: StyleTypeButton, vari: "danger_button", state: WidgetState{Hovered: true}, box: boxes["hover"], text: core.RGB(0xe8f0e0)},
		{name: "VariationPressedOffset", typ: StyleTypeButton, vari: "danger_button", state: WidgetState{Pressed: true}, box: boxes["hover"], text: core.RGB(0xe8f0e0), offset: core.Point{Y: 1}},
		{name: "VariationChain", typ: StyleTypeLabel, vari: "warning_title", text: core.RGB(0xfbbf24)},
		{name: "UnknownVariationUsesType", typ: StyleTypeButton, vari: "missing", box: boxes["normal"], text: core.RGB(0xe8f0e0)},
		{name: "VariationOfAnotherTypeStillTakesWidgetType", typ: StyleTypeButton, vari: "title", box: boxes["normal"], text: core.RGB(0xe8f0e0)},
		{name: "CycleEnds", typ: StyleTypeLabel, vari: "loop_a", text: core.RGB(0x010101)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := th.widgetStyle(tc.typ, tc.vari, tc.state)
			if got.box != tc.box || got.textColor != tc.text || got.offset != tc.offset || got.focusBox != tc.focus {
				t.Fatalf("widgetStyle = %+v, want box %p text %v offset %v focus %p", got, tc.box, tc.text, tc.offset, tc.focus)
			}
		})
	}

	plain := DefaultTheme()
	if got := plain.widgetStyle(StyleTypeButton, "danger_button", WidgetState{Pressed: true}); got != (resolvedStyle{}) {
		t.Fatalf("a theme without Styles resolved %+v", got)
	}
}

func TestStyleFontMergesBaseFirst(t *testing.T) {
	th, _ := styledTestTheme()
	f := th.styleFont(StyleTypeLabel, "warning_title")
	if f.Size != 32 || f.Weight != core.FontWeightBold || !f.Italic {
		t.Fatalf("warning_title font = %+v, want size 32 bold italic", f)
	}
	if f := th.styleFont(StyleTypeButton, ""); f.Family != "Forest Sans" || f.Size != 18 || f.Weight != th.Font.Weight {
		t.Fatalf("button font = %+v, want Forest Sans 18 over the theme font", f)
	}
	if f := th.styleFont(StyleTypePanel, ""); !reflect.DeepEqual(f, th.Font) {
		t.Fatalf("panel font = %+v, want the theme font %+v", f, th.Font)
	}
}

func fillColors(d *core.Drawing) []core.Color {
	var out []core.Color
	for _, op := range d.Ops {
		if op.Kind == core.DrawFillColor {
			out = append(out, op.Color)
		}
	}
	return out
}

func TestStyledWidgetsDraw(t *testing.T) {
	th, boxes := styledTestTheme()
	quit := &Button{Text: "Quit", Variation: "danger_button", Width: 120, Height: 40}
	ok := &Button{Text: "OK", Width: 120, Height: 40}
	inline := &Button{Text: "Inline", Background: core.RGB(0x00ff00), Width: 120, Height: 40}
	root := &Root{Theme: &th, Child: &VBox{Children: []Widget{quit, ok, inline}}}
	bounds := core.Bounds{Size: core.Size{Width: 200, Height: 200}}

	d := &core.Drawing{}
	root.Draw(d, bounds)
	fills := fillColors(d)
	for _, want := range []core.Color{boxes["danger"].Fill, boxes["normal"].Fill, core.RGB(0x00ff00)} {
		if !slices.Contains(fills, want) {
			t.Fatalf("fills %v lack %v", fills, want)
		}
	}
	if slices.Contains(fills, th.Background) {
		t.Fatalf("a styled button drew the theme's flat background")
	}

	root.hovered = ok
	d = &core.Drawing{}
	root.Draw(d, bounds)
	if !slices.Contains(fillColors(d), boxes["hover"].Fill) {
		t.Fatalf("hovered button did not draw the hover box")
	}

	root.hovered = nil
	root.hasFocus, root.focused = true, ok
	d = &core.Drawing{}
	root.Draw(d, bounds)
	if !slices.Contains(fillColors(d), boxes["focus"].BorderColor) {
		t.Fatalf("focused button did not draw the focus box")
	}
}

func TestPanelThemeStylesSubtree(t *testing.T) {
	outer, boxes := styledTestTheme()
	inner := DefaultTheme()
	inner.Font.Size = 30
	inner.Styles = map[string]WidgetStyle{
		StyleTypeButton: {Normal: StateStyle{Box: boxes["alt"]}},
		StyleTypePanel:  {Normal: StateStyle{Box: boxes["altPanel"]}},
	}
	outsideLabel := &Label{Text: "Wide text"}
	insideLabel := &Label{Text: "Wide text"}
	insideButton := &Button{Text: "Go", Width: 80, Height: 32}
	themed := &Panel{Theme: &inner, Child: &VBox{Children: []Widget{insideLabel, insideButton}}}
	root := &Root{Theme: &outer, TextScale: 1.5, Child: &VBox{Children: []Widget{outsideLabel, themed}}}

	d := &core.Drawing{}
	root.Draw(d, core.Bounds{Size: core.Size{Width: 600, Height: 400}})
	fills := fillColors(d)
	if !slices.Contains(fills, boxes["alt"].Fill) || !slices.Contains(fills, boxes["altPanel"].Fill) {
		t.Fatalf("subtree did not draw with the panel's theme: %v", fills)
	}
	if slices.Contains(fills, boxes["normal"].Fill) || slices.Contains(fills, boxes["panel"].Fill) {
		t.Fatalf("subtree drew with the inherited theme's styles: %v", fills)
	}
	if insideLabel.Bounds().Size.Height <= outsideLabel.Bounds().Size.Height {
		t.Fatalf("inside label height %v not larger than outside %v: the panel's font did not reach layout", insideLabel.Bounds().Size.Height, outsideLabel.Bounds().Size.Height)
	}

	parent := root.theme()
	scoped := scopeTheme(themed.Theme, &parent)
	if scoped.TextScale != 1.5 || scoped.measureCache != parent.measureCache {
		t.Fatalf("scoped theme TextScale %v cache shared %v, want the inherited scale and cache", scoped.TextScale, scoped.measureCache == parent.measureCache)
	}
	if scopeTheme(nil, &parent) != &parent {
		t.Fatalf("a panel without Theme did not keep the inherited theme")
	}
}
