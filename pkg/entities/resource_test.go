package entities_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/entities"
	"github.com/nsgo-dev/game/pkg/save"
)

type scoreResource struct {
	Points int `json:"points"`
	Combo  int `json:"combo"`
}

type rngResource struct {
	State uint64 `json:"state"`
}

type waveResource struct {
	Number int `json:"number"`
}

type transientBounds struct {
	Width, Height float64
}

func TestResourcesCRUDMutationAndLifecycle(t *testing.T) {
	// Nil world safety.
	entities.SetResource(nil, scoreResource{Points: 1})
	if v, ok := entities.Resource[scoreResource](nil); ok || v != nil {
		t.Fatalf("Resource on nil world = (%v, %v), want (nil, false)", v, ok)
	}
	entities.RemoveResource[scoreResource](nil)

	w := entities.NewWorld()
	if v, ok := entities.Resource[scoreResource](w); ok || v != nil {
		t.Fatalf("missing Resource = (%v, %v), want (nil, false)", v, ok)
	}

	entities.SetResource(w, scoreResource{Points: 10, Combo: 2})
	entities.SetResource(w, rngResource{State: 0xdeadbeef})

	sc, ok := entities.Resource[scoreResource](w)
	if !ok || *sc != (scoreResource{Points: 10, Combo: 2}) {
		t.Fatalf("Resource[scoreResource] = (%v, %v)", sc, ok)
	}

	// Mutate through returned pointer.
	sc.Points = 42
	sc.Combo = 5
	if sc2, ok := entities.Resource[scoreResource](w); !ok || *sc2 != (scoreResource{Points: 42, Combo: 5}) {
		t.Fatalf("pointer mutation not reflected: (%v, %v)", sc2, ok)
	}

	// Overwrite with SetResource.
	entities.SetResource(w, scoreResource{Points: 99, Combo: 1})
	if sc3, ok := entities.Resource[scoreResource](w); !ok || *sc3 != (scoreResource{Points: 99, Combo: 1}) {
		t.Fatalf("overwrite not reflected: (%v, %v)", sc3, ok)
	}

	// Steady-state Resource read and SetResource overwrite allocate zero bytes.
	if a := testing.AllocsPerRun(100, func() {
		entities.SetResource(w, scoreResource{Points: 100, Combo: 3})
		if v, ok := entities.Resource[scoreResource](w); !ok || v.Points != 100 {
			t.Fatal("unexpected resource value")
		}
	}); a != 0 {
		t.Fatalf("steady-state resource set/get allocated %.1f times/run, want 0", a)
	}

	// RemoveResource deletes only the targeted type.
	entities.RemoveResource[rngResource](w)
	if _, ok := entities.Resource[rngResource](w); ok {
		t.Fatal("rngResource survived RemoveResource")
	}
	if _, ok := entities.Resource[scoreResource](w); !ok {
		t.Fatal("RemoveResource[rngResource] removed scoreResource")
	}

	// Clear keeps world resources while removing entities.
	e := w.Spawn()
	entities.Set(w, e, qA{V: 7})
	entities.SetResource(w, rngResource{State: 12345})
	w.Clear()
	if w.Count() != 0 || w.Alive(e) {
		t.Fatalf("Clear did not remove entities: count=%d alive=%v", w.Count(), w.Alive(e))
	}
	if sc, ok := entities.Resource[scoreResource](w); !ok || sc.Points != 100 {
		t.Fatalf("Clear removed scoreResource: (%v, %v)", sc, ok)
	}
	if rng, ok := entities.Resource[rngResource](w); !ok || rng.State != 12345 {
		t.Fatalf("Clear removed rngResource: (%v, %v)", rng, ok)
	}

	// Reset clears world resources while keeping registered resource codecs.
	if err := entities.RegisterResourceCodec[scoreResource](w, "score"); err != nil {
		t.Fatalf("RegisterResourceCodec: %v", err)
	}
	w.Reset()
	if _, ok := entities.Resource[scoreResource](w); ok {
		t.Fatal("scoreResource survived Reset")
	}
	if _, ok := entities.Resource[rngResource](w); ok {
		t.Fatal("rngResource survived Reset")
	}
	// Registered resource codec still works after Reset.
	entities.SetResource(w, scoreResource{Points: 77, Combo: 1})
	snap, err := w.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot after Reset: %v", err)
	}
	if len(snap.Resources) != 1 || snap.Resources[0].Name != "score" {
		t.Fatalf("Snapshot after Reset resources = %+v, want [score]", snap.Resources)
	}

	// Dispose clears resources and subsequent calls are no-ops.
	w.Dispose()
	if _, ok := entities.Resource[scoreResource](w); ok {
		t.Fatal("scoreResource survived Dispose")
	}
	entities.SetResource(w, scoreResource{Points: 1})
	if _, ok := entities.Resource[scoreResource](w); ok {
		t.Fatal("SetResource on disposed world succeeded")
	}
	if err := entities.RegisterResourceCodec[waveResource](w, "wave"); !errors.Is(err, entities.ErrWorldDisposed) {
		t.Fatalf("RegisterResourceCodec on disposed world = %v, want ErrWorldDisposed", err)
	}
}

func TestRegisterResourceCodecValidation(t *testing.T) {
	if err := entities.RegisterResourceCodec[scoreResource](nil, "score"); err == nil {
		t.Fatal("RegisterResourceCodec(nil, ...) succeeded, want error")
	}
	w := entities.NewWorld()
	if err := entities.RegisterResourceCodec[scoreResource](w, ""); !errors.Is(err, entities.ErrEmptyCodecName) {
		t.Fatalf("empty name err = %v, want ErrEmptyCodecName", err)
	}
	if err := entities.RegisterResourceCodec[scoreResource](w, "   "); !errors.Is(err, entities.ErrEmptyCodecName) {
		t.Fatalf("whitespace name err = %v, want ErrEmptyCodecName", err)
	}
	if err := entities.RegisterResourceCodec[scoreResource](w, "score"); err != nil {
		t.Fatalf("RegisterResourceCodec score: %v", err)
	}
	if err := entities.RegisterResourceCodec[waveResource](w, "score"); !errors.Is(err, entities.ErrDuplicateCodec) {
		t.Fatalf("duplicate name err = %v, want ErrDuplicateCodec", err)
	}
	if err := entities.RegisterResourceCodec[scoreResource](w, "score2"); !errors.Is(err, entities.ErrDuplicateCodec) {
		t.Fatalf("duplicate type err = %v, want ErrDuplicateCodec", err)
	}
	// Component codec namespace is independent from resource codec namespace.
	if err := entities.RegisterCodec[scoreResource](w, "score"); err != nil {
		t.Fatalf("component codec with same name as resource codec failed: %v", err)
	}
}

func TestResourceSnapshotRoundTripDeterminismAndBackwardCompat(t *testing.T) {
	// World with no registered resources emits JSON without a "resources" key.
	plain := entities.NewWorld()
	_ = entities.RegisterCodec[hp](plain, "hp")
	pe := plain.Spawn()
	entities.Set(plain, pe, hp{Value: 5})
	entities.SetResource(plain, transientBounds{Width: 800, Height: 600})
	plainSnap, err := plain.Snapshot()
	if err != nil {
		t.Fatalf("plain Snapshot: %v", err)
	}
	plainJSON, err := json.Marshal(plainSnap)
	if err != nil {
		t.Fatalf("marshal plain Snapshot: %v", err)
	}
	if bytes.Contains(plainJSON, []byte(`"resources"`)) {
		t.Fatalf("snapshot without registered resources included resources field: %s", plainJSON)
	}

	// Register codecs in non-alphabetical order; snapshot must emit them sorted by name.
	w := entities.NewWorld()
	_ = entities.RegisterCodec[hp](w, "hp")
	_ = entities.RegisterResourceCodec[waveResource](w, "wave")
	_ = entities.RegisterResourceCodec[scoreResource](w, "score")
	_ = entities.RegisterResourceCodec[rngResource](w, "rng")

	hero := w.Spawn()
	entities.Set(w, hero, hp{Value: 100})
	entities.SetResource(w, waveResource{Number: 4})
	entities.SetResource(w, scoreResource{Points: 2500, Combo: 7})
	entities.SetResource(w, rngResource{State: 987654321})
	entities.SetResource(w, transientBounds{Width: 1920, Height: 1080}) // unregistered

	snap1, err := w.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot 1: %v", err)
	}
	snap2, err := w.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot 2: %v", err)
	}
	b1, _ := json.Marshal(snap1)
	b2, _ := json.Marshal(snap2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic snapshot JSON:\n%s\nvs\n%s", b1, b2)
	}
	if len(snap1.Resources) != 3 {
		t.Fatalf("got %d resources, want 3 (unregistered excluded)", len(snap1.Resources))
	}
	gotNames := []string{snap1.Resources[0].Name, snap1.Resources[1].Name, snap1.Resources[2].Name}
	if gotNames[0] != "rng" || gotNames[1] != "score" || gotNames[2] != "wave" {
		t.Fatalf("resource order = %v, want [rng score wave]", gotNames)
	}

	// Round-trip through SaveWorld / LoadWorld.
	store := save.NewFileStore(t.TempDir())
	if err := entities.SaveWorld(store, "slot1", w); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	dst := entities.NewWorld()
	_ = entities.RegisterCodec[hp](dst, "hp")
	_ = entities.RegisterResourceCodec[scoreResource](dst, "score")
	_ = entities.RegisterResourceCodec[rngResource](dst, "rng")
	_ = entities.RegisterResourceCodec[waveResource](dst, "wave")
	if err := entities.LoadWorld(store, "slot1", dst); err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if !dst.Alive(hero) {
		t.Fatalf("hero not alive after LoadWorld")
	}
	if sc, ok := entities.Resource[scoreResource](dst); !ok || *sc != (scoreResource{Points: 2500, Combo: 7}) {
		t.Fatalf("restored score = (%v, %v)", sc, ok)
	}
	if rng, ok := entities.Resource[rngResource](dst); !ok || rng.State != 987654321 {
		t.Fatalf("restored rng = (%v, %v)", rng, ok)
	}
	if wv, ok := entities.Resource[waveResource](dst); !ok || wv.Number != 4 {
		t.Fatalf("restored wave = (%v, %v)", wv, ok)
	}
	if _, ok := entities.Resource[transientBounds](dst); ok {
		t.Fatal("unregistered transient resource leaked through snapshot")
	}

	// Legacy snapshot without "resources" loads cleanly and clears prior resources on dst.
	var legacySnap entities.WorldSnapshot
	if err := json.Unmarshal(plainJSON, &legacySnap); err != nil {
		t.Fatalf("unmarshal legacy snapshot: %v", err)
	}
	if err := dst.Restore(legacySnap); err != nil {
		t.Fatalf("Restore legacy snapshot: %v", err)
	}
	if _, ok := entities.Resource[scoreResource](dst); ok {
		t.Fatal("prior scoreResource survived restore of legacy snapshot without resources")
	}
	if h, ok := entities.Get[hp](dst, pe); !ok || h.Value != 5 {
		t.Fatalf("legacy entity hp = (%v, %v), want 5", h, ok)
	}
}

func TestResourceSnapshotAtomicOnFailureAndRollback(t *testing.T) {
	w := entities.NewWorld()
	_ = entities.RegisterCodec[hp](w, "hp")
	_ = entities.RegisterResourceCodec[scoreResource](w, "score")
	_ = entities.RegisterResourceCodec[rngResource](w, "rng")
	_ = entities.RegisterResourceCodec[waveResource](w, "wave")

	e1 := w.Spawn()
	entities.Set(w, e1, hp{Value: 50})
	entities.SetResource(w, scoreResource{Points: 100, Combo: 2})
	entities.SetResource(w, rngResource{State: 111})

	// Capture frame-1 snapshot before waveResource is added.
	frame1, err := w.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot frame1: %v", err)
	}

	// Advance simulation: mutate entity & resources, spawn a second entity, add waveResource.
	e2 := w.Spawn()
	entities.Set(w, e2, hp{Value: 20})
	entities.Set(w, e1, hp{Value: 10})
	entities.SetResource(w, scoreResource{Points: 999, Combo: 9})
	entities.SetResource(w, rngResource{State: 222})
	entities.SetResource(w, waveResource{Number: 3})

	assertFrame2Intact := func(t *testing.T, reason string) {
		t.Helper()
		if w.Count() != 2 || !w.Alive(e1) || !w.Alive(e2) {
			t.Fatalf("%s: entities mutated: count=%d e1=%v e2=%v", reason, w.Count(), w.Alive(e1), w.Alive(e2))
		}
		if h, ok := entities.Get[hp](w, e1); !ok || h.Value != 10 {
			t.Fatalf("%s: e1 hp mutated: (%v, %v)", reason, h, ok)
		}
		if sc, ok := entities.Resource[scoreResource](w); !ok || *sc != (scoreResource{Points: 999, Combo: 9}) {
			t.Fatalf("%s: score mutated: (%v, %v)", reason, sc, ok)
		}
		if rng, ok := entities.Resource[rngResource](w); !ok || rng.State != 222 {
			t.Fatalf("%s: rng mutated: (%v, %v)", reason, rng, ok)
		}
		if wv, ok := entities.Resource[waveResource](w); !ok || wv.Number != 3 {
			t.Fatalf("%s: wave mutated: (%v, %v)", reason, wv, ok)
		}
	}

	// 1. Unknown resource codec refuses restore and leaves both entities and resources untouched.
	err = w.Restore(entities.WorldSnapshot{
		Entities: frame1.Entities,
		Resources: []entities.ResourceSnapshot{
			{Name: "score", Data: json.RawMessage(`{"points":1,"combo":1}`)},
			{Name: "no_such_resource", Data: json.RawMessage(`{}`)},
		},
	})
	if !errors.Is(err, entities.ErrUnknownCodec) {
		t.Fatalf("unknown resource err = %v, want ErrUnknownCodec", err)
	}
	assertFrame2Intact(t, "unknown resource codec")

	// 2. Malformed resource JSON leaves both entities and resources untouched.
	err = w.Restore(entities.WorldSnapshot{
		Entities: frame1.Entities,
		Resources: []entities.ResourceSnapshot{
			{Name: "score", Data: json.RawMessage(`{"points":"not-an-int"}`)},
		},
	})
	if err == nil {
		t.Fatal("malformed resource JSON succeeded, want error")
	}
	assertFrame2Intact(t, "malformed resource JSON")

	// 3. Duplicate resource name in snapshot is refused atomically.
	err = w.Restore(entities.WorldSnapshot{
		Entities: frame1.Entities,
		Resources: []entities.ResourceSnapshot{
			{Name: "score", Data: json.RawMessage(`{"points":1,"combo":1}`)},
			{Name: "score", Data: json.RawMessage(`{"points":2,"combo":2}`)},
		},
	})
	if !errors.Is(err, entities.ErrInvalidSnapshot) {
		t.Fatalf("duplicate resource err = %v, want ErrInvalidSnapshot", err)
	}
	assertFrame2Intact(t, "duplicate resource")

	// 4. Empty resource name in snapshot is refused atomically.
	err = w.Restore(entities.WorldSnapshot{
		Entities:  frame1.Entities,
		Resources: []entities.ResourceSnapshot{{Name: "", Data: json.RawMessage(`{}`)}},
	})
	if !errors.Is(err, entities.ErrInvalidSnapshot) {
		t.Fatalf("empty resource name err = %v, want ErrInvalidSnapshot", err)
	}
	assertFrame2Intact(t, "empty resource name")

	// 5. Entity/component decode failure leaves existing resources untouched too.
	err = w.Restore(entities.WorldSnapshot{
		Entities: []entities.EntitySnapshot{{
			Index:      0,
			Generation: 1,
			Components: []entities.ComponentSnapshot{{Type: "unknown_comp", Data: json.RawMessage(`{}`)}},
		}},
		Resources: []entities.ResourceSnapshot{
			{Name: "score", Data: json.RawMessage(`{"points":1,"combo":1}`)},
		},
	})
	if !errors.Is(err, entities.ErrUnknownCodec) {
		t.Fatalf("unknown component err = %v, want ErrUnknownCodec", err)
	}
	assertFrame2Intact(t, "unknown component codec")

	// 6. Rollback to frame1 restores entities AND resources atomically and removes waveResource.
	if err := w.Restore(frame1); err != nil {
		t.Fatalf("rollback Restore(frame1): %v", err)
	}
	if w.Count() != 1 || !w.Alive(e1) || w.Alive(e2) {
		t.Fatalf("after rollback: count=%d e1=%v e2=%v", w.Count(), w.Alive(e1), w.Alive(e2))
	}
	if h, ok := entities.Get[hp](w, e1); !ok || h.Value != 50 {
		t.Fatalf("after rollback e1 hp = (%v, %v), want 50", h, ok)
	}
	if sc, ok := entities.Resource[scoreResource](w); !ok || *sc != (scoreResource{Points: 100, Combo: 2}) {
		t.Fatalf("after rollback score = (%v, %v), want {100 2}", sc, ok)
	}
	if rng, ok := entities.Resource[rngResource](w); !ok || rng.State != 111 {
		t.Fatalf("after rollback rng = (%v, %v), want 111", rng, ok)
	}
	if _, ok := entities.Resource[waveResource](w); ok {
		t.Fatal("after rollback waveResource was not removed")
	}

	// Unencodable resource (NaN) fails Snapshot cleanly.
	type badFloat struct{ V float64 }
	_ = entities.RegisterResourceCodec[badFloat](w, "bad")
	entities.SetResource(w, badFloat{V: math.NaN()})
	if _, err := w.Snapshot(); err == nil {
		t.Fatal("Snapshot with NaN resource succeeded, want error")
	}
}

func TestResourceSavePartStagedRestoreAndReset(t *testing.T) {
	store := save.NewFileStore(t.TempDir())
	w1 := entities.NewWorld()
	_ = entities.RegisterResourceCodec[scoreResource](w1, "score")
	entities.SetResource(w1, scoreResource{Points: 555, Combo: 4})

	g1 := save.NewGame()
	g1.Register("world", 1, w1.SavePart())
	if err := g1.Save(store, "slot1"); err != nil {
		t.Fatalf("Save slot1: %v", err)
	}

	// Save a second slot without the world part to verify SavePart reset clears resources.
	gEmpty := save.NewGame()
	if err := gEmpty.Save(store, "empty"); err != nil {
		t.Fatalf("Save empty: %v", err)
	}

	w2 := entities.NewWorld()
	_ = entities.RegisterResourceCodec[scoreResource](w2, "score")
	g2 := save.NewGame()
	g2.Register("world", 1, w2.SavePart())
	if err := g2.Load(store, "slot1"); err != nil {
		t.Fatalf("Load slot1: %v", err)
	}
	if sc, ok := entities.Resource[scoreResource](w2); !ok || *sc != (scoreResource{Points: 555, Combo: 4}) {
		t.Fatalf("SavePart loaded score = (%v, %v), want {555 4}", sc, ok)
	}

	if err := g2.Load(store, "empty"); err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if _, ok := entities.Resource[scoreResource](w2); ok {
		t.Fatal("SavePart reset did not clear resource")
	}
}
