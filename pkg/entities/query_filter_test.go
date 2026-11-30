package entities_test

import (
	"github.com/nsgo-dev/game/pkg/entities"
	"testing"
)

func TestEach1WithoutSkipsExcludedComponents(t *testing.T) {
	w := entities.NewWorld()
	a := w.Spawn()
	b := w.Spawn()
	entities.Set(w, a, 1)
	entities.Set(w, b, 2)
	entities.Set(w, b, struct{ Dead bool }{true})
	var got []entities.Entity
	entities.Each1Without[int, struct{ Dead bool }](w, func(e entities.Entity, _ *int) bool { got = append(got, e); return true })
	if len(got) != 1 || got[0] != a {
		t.Fatalf("got %v, want [%v]", got, a)
	}
}

func TestEach1WithoutDoesNotAllocate(t *testing.T) {
	type dead struct{}
	w := entities.NewWorld()
	for i := range 8 {
		e := w.Spawn()
		entities.Set(w, e, i)
		if i%2 == 0 {
			entities.Set(w, e, dead{})
		}
	}
	sum := 0
	if a := testing.AllocsPerRun(100, func() {
		entities.Each1Without[int, dead](w, func(_ entities.Entity, v *int) bool {
			sum += *v
			return true
		})
	}); a != 0 {
		t.Fatalf("Each1Without allocated %.1f times/run, want 0", a)
	}
	_ = sum
}
