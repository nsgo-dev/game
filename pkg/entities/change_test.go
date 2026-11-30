package entities

import (
	"testing"
	"time"
)

type changeHealth struct{ HP int }

func TestChangeJournalAddedChangedRemovedAndMut(t *testing.T) {
	w := NewWorld()
	e := w.Spawn()
	start := w.ChangeTick()
	Set(w, e, changeHealth{HP: 10})
	addedAt := start
	var added, changed, removed int
	AddedSince(w, 0, func(got Entity, h *changeHealth) bool {
		if got != e || h.HP != 10 {
			t.Errorf("added=%v %+v", got, h)
		}
		added++
		return true
	})
	if added != 1 {
		t.Fatalf("added=%d", added)
	}
	if h, ok := Mut[changeHealth](w, e); !ok {
		t.Fatal("Mut missing")
	} else {
		h.HP = 20
	}
	ChangedSince(w, addedAt, func(got Entity, h *changeHealth) bool {
		if got != e || h.HP != 20 {
			t.Errorf("changed=%v %+v", got, h)
		}
		changed++
		return true
	})
	if changed != 1 {
		t.Fatalf("changed=%d", changed)
	}
	Remove[changeHealth](w, e)
	RemovedSince[changeHealth](w, addedAt, func(got Entity) bool {
		if got != e {
			t.Errorf("removed=%v", got)
		}
		removed++
		return true
	})
	if removed != 1 {
		t.Fatalf("removed=%d", removed)
	}
}

func TestChangeJournalEachSystemSeesChangesAfterItsRun(t *testing.T) {
	w := NewWorld()
	e := w.Spawn()
	Set(w, e, changeHealth{HP: 1})
	baseline := w.ChangeTick()
	s := NewScheduler()
	var first, second int
	_ = s.AddSystem("writer", func(w *World, _ time.Duration) { MarkChanged[changeHealth](w, e) })
	_ = s.AddSystem("reader1", func(w *World, _ time.Duration) {
		ChangedSince(w, baseline, func(Entity, *changeHealth) bool { first++; return true })
	})
	_ = s.AddSystem("reader2", func(w *World, _ time.Duration) {
		ChangedSince(w, baseline, func(Entity, *changeHealth) bool { second++; return true })
	})
	if err := s.Step(w, 0); err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 1 {
		t.Fatalf("readers did not each see change: first=%d second=%d", first, second)
	}
}

func BenchmarkChangedSince(b *testing.B) {
	w := NewWorld()
	for i := 0; i < 10000; i++ {
		Set(w, w.Spawn(), changeHealth{HP: i})
	}
	since := w.ChangeTick()
	for i := 0; i < 100; i++ {
		Set(w, MakeEntity(uint32(i), 1), changeHealth{HP: i + 1})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ChangedSince(w, since, func(Entity, *changeHealth) bool { return true })
	}
}

func TestChangeTickOrdersLaterChangesAfterIt(t *testing.T) {
	w := NewWorld()
	e := w.Spawn()
	w.ChangeTick()
	Set(w, e, changeHealth{HP: 1})
	since := w.ChangeTick()
	MarkChanged[changeHealth](w, e)
	var added, changed int
	AddedSince(w, since, func(Entity, *changeHealth) bool { added++; return true })
	ChangedSince(w, since, func(Entity, *changeHealth) bool { changed++; return true })
	if added != 0 || changed != 1 {
		t.Fatalf("since a tick taken after Set: added=%d changed=%d, want 0 and 1", added, changed)
	}
	w.Reset()
	f := w.Spawn()
	Set(w, f, changeHealth{HP: 2})
	added = 0
	AddedSince(w, since, func(Entity, *changeHealth) bool { added++; return true })
	if added != 1 {
		t.Fatalf("after Reset: added=%d, want 1 (the clock must not go back)", added)
	}
}

func TestChangeJournalSystemSeesLaterStepsChangesOnce(t *testing.T) {
	w := NewWorld()
	e := w.Spawn()
	Set(w, e, changeHealth{HP: 1})
	s := NewScheduler()
	write := false
	lastRun := w.ChangeTick()
	var seen []int
	_ = s.AddSystem("writer", func(w *World, _ time.Duration) {
		if write {
			if h, ok := Mut[changeHealth](w, e); ok {
				h.HP++
			}
		}
	})
	_ = s.AddSystem("reader", func(w *World, _ time.Duration) {
		n := 0
		ChangedSince(w, lastRun, func(Entity, *changeHealth) bool { n++; return true })
		seen = append(seen, n)
		lastRun = w.ChangeTick()
	})
	for step := 0; step < 3; step++ {
		write = step == 1
		if err := s.Step(w, 0); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 3 || seen[0] != 0 || seen[1] != 1 || seen[2] != 0 {
		t.Fatalf("reader saw %v changes per step, want [0 1 0]", seen)
	}
}
