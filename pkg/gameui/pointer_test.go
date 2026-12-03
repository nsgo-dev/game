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

func TestParsePointerFilter(t *testing.T) {
	for _, test := range []struct {
		value string
		want  gameui.PointerFilter
	}{
		{"", gameui.PointerStop},
		{"stop", gameui.PointerStop},
		{"pass", gameui.PointerPass},
		{"ignore", gameui.PointerIgnore},
	} {
		got, ok := gameui.ParsePointerFilter(test.value)
		if !ok || got != test.want {
			t.Fatalf("ParsePointerFilter(%q) = %v, %v, want %v, true", test.value, got, ok, test.want)
		}
	}
	if _, ok := gameui.ParsePointerFilter("bubble"); ok {
		t.Fatal("unknown pointer filter accepted")
	}
}
