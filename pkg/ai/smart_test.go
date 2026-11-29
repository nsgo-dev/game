package ai_test

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/game/pkg/ai"
)

func newBenchRegistry() *ai.SmartObjects {
	s := ai.NewSmartObjects()
	s.Register(ai.SmartObject{ID: "bench", X: 1, Y: 1, Slots: []ai.SmartSlot{{ID: "b", Tags: []string{"sit"}}, {ID: "a", Tags: []string{"sit", "rest"}}}})
	s.Register(ai.SmartObject{ID: "anvil", X: 2, Y: 0, Slots: []ai.SmartSlot{{ID: "work", Tags: []string{"craft"}}}})
	s.Register(ai.SmartObject{ID: "far", X: 50, Y: 50, Slots: []ai.SmartSlot{{ID: "a", Tags: []string{"sit"}}}})
	return s
}

func TestSmartObjectsFindInRadiusFiltersAndOrders(t *testing.T) {
	s := newBenchRegistry()
	got := s.FindInRadius(0, 0, 3, ai.SmartQuery{})
	want := []ai.SmartClaim{{ObjectID: "anvil", SlotID: "work"}, {ObjectID: "bench", SlotID: "a"}, {ObjectID: "bench", SlotID: "b"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("all in radius = %v, want %v", got, want)
	}
	got = s.FindInRadius(0, 0, 3, ai.SmartQuery{Tags: []string{"sit", "rest"}})
	if want := []ai.SmartClaim{{ObjectID: "bench", SlotID: "a"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sit+rest = %v, want %v", got, want)
	}
	if _, ok := s.Claim("one", "bench", "a"); !ok {
		t.Fatal("claim failed")
	}
	got = s.FindInRadius(0, 0, 3, ai.SmartQuery{Tags: []string{"sit"}})
	if want := []ai.SmartClaim{{ObjectID: "bench", SlotID: "b"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("free sit slots = %v, want %v", got, want)
	}
}

func TestSmartObjectsTwoAgentsNeverShareASlot(t *testing.T) {
	s := newBenchRegistry()
	c, ok := s.Claim("one", "bench", "a")
	if !ok || !s.Use(c) {
		t.Fatalf("claim = %+v, %v", c, ok)
	}
	if _, ok := s.Claim("two", "bench", "a"); ok {
		t.Fatal("second agent claimed a held slot")
	}
	if s.Release(ai.SmartClaim{ObjectID: "bench", SlotID: "a", Agent: "two"}) {
		t.Fatal("an agent released a slot it does not hold")
	}
	if !s.Use(c) {
		t.Fatal("holder lost the slot")
	}
	if !s.Release(c) || s.Use(c) {
		t.Fatal("release did not free the slot")
	}
	if _, ok := s.Claim("two", "bench", "a"); !ok {
		t.Fatal("freed slot could not be claimed")
	}
	if _, ok := s.Claim("", "bench", "b"); ok {
		t.Fatal("empty agent ID claimed a slot")
	}
	if _, ok := s.Claim("one", "bench", "missing"); ok {
		t.Fatal("claimed a slot that does not exist")
	}
}

func TestSmartObjectsDisableReleasesAndCallsBack(t *testing.T) {
	s := newBenchRegistry()
	var released []ai.SmartClaim
	s.SetOnReleased(func(c ai.SmartClaim) {
		released = append(released, c)
		if got := s.FindInRadius(0, 0, 3, ai.SmartQuery{Tags: []string{"sit"}}); len(got) != 0 {
			t.Errorf("callback saw the disabled object's slots: %v", got)
		}
	})
	b, _ := s.Claim("two", "bench", "b")
	a, _ := s.Claim("one", "bench", "a")
	s.Disable("bench")
	want := []ai.SmartClaim{a, b}
	if !reflect.DeepEqual(released, want) {
		t.Fatalf("released = %v, want %v", released, want)
	}
	if s.Use(a) || s.Use(b) {
		t.Fatal("claims survived disable")
	}
	if _, ok := s.Claim("three", "bench", "a"); ok {
		t.Fatal("claimed a slot on a disabled object")
	}
	s.Enable("bench")
	if _, ok := s.Claim("three", "bench", "a"); !ok {
		t.Fatal("re-enabled object's slot could not be claimed")
	}
}

func TestSmartObjectsSnapshotRoundTrip(t *testing.T) {
	s := newBenchRegistry()
	c, _ := s.Claim("one", "bench", "a")
	snap := s.Snapshot()
	s.Release(c)
	s.Disable("anvil")
	s.Restore(snap)
	if got := s.Snapshot(); !reflect.DeepEqual(got, snap) {
		t.Fatalf("snapshot after restore = %+v, want %+v", got, snap)
	}
	if !s.Use(c) {
		t.Fatal("restore lost the claim")
	}
	if _, ok := s.Claim("two", "bench", "a"); ok {
		t.Fatal("restored claim was free")
	}
	if _, ok := s.Claim("two", "anvil", "work"); !ok {
		t.Fatal("restore did not re-enable the anvil")
	}
	snap.Objects[1].Slots[0].Agent = ""
	if !s.Use(c) {
		t.Fatal("editing the snapshot after Restore changed the registry")
	}
}

func TestSmartObjectsRegisterCopiesSlots(t *testing.T) {
	s := ai.NewSmartObjects()
	slots := []ai.SmartSlot{{ID: "b"}, {ID: "a"}}
	s.Register(ai.SmartObject{ID: "bench", Slots: slots})
	if slots[0].ID != "b" {
		t.Fatal("Register sorted the caller's slice")
	}
	if _, ok := s.Claim("one", "bench", "a"); !ok {
		t.Fatal("claim failed")
	}
	if slots[1].Agent != "" {
		t.Fatal("Claim wrote into the caller's slice")
	}
}
