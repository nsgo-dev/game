package gameui_test

import (
	"github.com/nsgo-dev/game/pkg/gameui"
	"testing"
)

func TestResolvePointerFilter(t *testing.T) {
	if !gameui.ResolvePointerFilter(gameui.PointerStop, true).Consumed {
		t.Fatal("stop did not consume")
	}
	if gameui.ResolvePointerFilter(gameui.PointerPass, true).Consumed {
		t.Fatal("pass consumed")
	}
	if gameui.ResolvePointerFilter(gameui.PointerIgnore, true).Hit {
		t.Fatal("ignore hit")
	}
}

func TestPointerFilterShouldConsumeMatchesResolve(t *testing.T) {
	for _, f := range []gameui.PointerFilter{gameui.PointerStop, gameui.PointerPass, gameui.PointerIgnore} {
		if got, want := f.ShouldConsume(), gameui.ResolvePointerFilter(f, true).Consumed; got != want {
			t.Fatalf("filter %d: ShouldConsume = %v, ResolvePointerFilter consumed = %v", f, got, want)
		}
	}
}
