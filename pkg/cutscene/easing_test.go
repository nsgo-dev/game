package cutscene

import (
	"github.com/nsgo-dev/game/pkg/resource"
	"testing"
)

func TestExtendedEasingMatchesResourceInterp(t *testing.T) {
	for _, name := range resource.Interps() {
		if name == resource.InterpBezier {
			continue
		}
		e := Easing(name)
		for _, u := range []float64{0, .25, .5, .75, 1} {
			if got, want := e.At(u), resource.Interp(name).Eval(u); got != want {
				t.Errorf("%s(%v): got %v want %v", name, u, got, want)
			}
		}
	}
}
