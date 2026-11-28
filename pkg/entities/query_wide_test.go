package entities_test

import (
	"github.com/nsgo-dev/game/pkg/entities"
	"testing"
)

type qA struct{ V int }
type qB struct{}
type qC struct{}
type qD struct{}

func TestEach4IntersectionOrder(t *testing.T) {
	w := entities.NewWorld()
	e0 := w.Spawn()
	e1 := w.Spawn()
	e2 := w.Spawn()
	entities.Set(w, e0, qA{0})
	entities.Set(w, e1, qA{1})
	entities.Set(w, e2, qA{2})
	for _, e := range []entities.Entity{e0, e1} {
		entities.Set(w, e, qB{})
		entities.Set(w, e, qC{})
		entities.Set(w, e, qD{})
	}
	var got []entities.Entity
	entities.Each4[qA, qB, qC, qD](w, func(e entities.Entity, _ *qA, _ *qB, _ *qC, _ *qD) bool { got = append(got, e); return true })
	if len(got) != 2 || got[0] != e0 || got[1] != e1 {
		t.Fatalf("got=%v", got)
	}
}
