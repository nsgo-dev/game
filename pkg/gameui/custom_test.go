package gameui_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type customProbe struct {
	drawn     []core.Bounds
	focusable bool
	hitLeft   bool
}

func (p *customProbe) Measure(gameui.MeasureContext) core.Size {
	return core.Size{Width: 40, Height: 30}
}

func (p *customProbe) Draw(_ *core.Drawing, b core.Bounds, _ gameui.WidgetState, _ *gameui.Theme) {
	p.drawn = append(p.drawn, b)
}

type focusableProbe struct{ customProbe }

func (p *focusableProbe) Focusable() bool { return p.focusable }

type hitProbe struct{ customProbe }

func (p *hitProbe) HitTest(pt core.Point) bool {
	return pt.X < 20
}

func TestCustomWidgetMeasuresLaysOutAndDraws(t *testing.T) {
	p := &customProbe{}
	c := &gameui.Custom{Impl: p, MinWidth: 50}
	root := gameui.NewRoot(&gameui.HBox{Children: []gameui.Widget{c}})
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.Canvas{
			Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)},
			Draw: func(d *core.Drawing, size core.Size) {
				root.Draw(d, core.Bounds{Size: size})
			},
		}
	})
	b := c.Bounds()
	if b.Size.Width != 50 || b.Size.Height == 0 {
		t.Fatalf("bounds = %v, want the measured size widened to MinWidth 50", b)
	}
	if len(p.drawn) == 0 || p.drawn[len(p.drawn)-1] != b {
		t.Fatalf("drawn = %v, want the laid-out bounds %v", p.drawn, b)
	}
}

func TestCustomWidgetFocusAndHitTesting(t *testing.T) {
	bounds := core.Bounds{Size: core.Size{Width: 200, Height: 100}}

	plain := &gameui.Custom{Impl: &customProbe{}, Width: 40, Height: 30}
	root := gameui.NewRoot(plain)
	root.Layout(bounds)
	if !root.FocusNext() || root.Focused() != gameui.Widget(plain) {
		t.Fatal("a custom widget without Focusable should take focus")
	}

	off := &gameui.Custom{Impl: &focusableProbe{}, Width: 40, Height: 30}
	root = gameui.NewRoot(off)
	root.Layout(bounds)
	if root.FocusNext() {
		t.Fatal("Focusable() false should keep the widget out of focus order")
	}

	empty := &gameui.Custom{Width: 40, Height: 30}
	root = gameui.NewRoot(empty)
	root.Layout(bounds)
	if root.FocusNext() {
		t.Fatal("a custom widget without Impl should not take focus")
	}

	hit := &gameui.Custom{Impl: &hitProbe{}, Width: 40, Height: 30}
	root = gameui.NewRoot(hit)
	root.Layout(bounds)
	origin := hit.Bounds().Origin
	if root.HitTest(core.Point{X: 10, Y: origin.Y + 5}) != gameui.Widget(hit) {
		t.Fatal("HitTest true should hit the widget")
	}
	if root.HitTest(core.Point{X: 30, Y: origin.Y + 5}) != nil {
		t.Fatal("HitTest false should miss the widget inside its bounds")
	}
}
