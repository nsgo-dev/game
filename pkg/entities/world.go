package entities

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/core"
)

// Zero is the invalid entity handle. Live entities always have a non-zero generation, so Zero is never alive.
const Zero Entity = 0

// ErrWorldDisposed reports an operation attempted on a World that has been disposed.
var ErrWorldDisposed = errors.New("entities: world is disposed")

// ErrParallelMutation reports a structural World or Store mutation attempted while a parallel query (ParEach1..ParEach4 or ParReduce1..ParReduce4) is running.
var ErrParallelMutation = errors.New("entities: structural mutation forbidden during parallel query")

// Entity is a 64-bit generational handle identifying an entity in a World.
//
// The low 32 bits store the slot index and the high 32 bits store the slot's generation. When an entity is destroyed, its slot is recycled with an incremented generation, so stale handles never alias newly spawned entities.
type Entity uint64

func makeEntity(index, generation uint32) Entity {
	return Entity(generation)<<32 | Entity(index)
}

// MakeEntity constructs a generational Entity handle from its 32-bit slot index and generation.
// It returns Zero when generation is 0.
func MakeEntity(index, generation uint32) Entity {
	if generation == 0 {
		return Zero
	}
	return makeEntity(index, generation)
}

// Index returns the entity's 32-bit slot index.
func (e Entity) Index() uint32 { return uint32(e) }

// Generation returns the entity's 32-bit generation counter (0 for Zero).
func (e Entity) Generation() uint32 { return uint32(e >> 32) }

// IsZero reports whether e is the invalid Zero handle.
func (e Entity) IsZero() bool { return e == Zero }

// String formats e as "Entity(index:generation)" or "Entity(0)" for Zero.
func (e Entity) String() string {
	if e == Zero {
		return "Entity(0)"
	}
	return fmt.Sprintf("Entity(%d:%d)", e.Index(), e.Generation())
}

const (
	slotDead       uint8 = 0
	slotAlive      uint8 = 1
	slotReserved   uint8 = 2
	slotDestroying uint8 = 3
)

// World owns entities, their typed component stores, typed world resources, and registered serialization codecs.
//
// The zero value of World is ready to use; NewWorld returns a freshly allocated one.
type World struct {
	gens   []uint32
	states []uint8
	free   []uint32
	// floorGens is lazily allocated only when Restore rolls a live slot back to
	// a generation below the next unused generation this World already reached.
	// A non-zero floorGens[i] requires slot i to advance to at least floorGens[i]
	// the next time it dies, preventing handles from before the rollback from
	// aliasing future spawns.
	floorGens []uint32
	count     int

	stores []anyStore
	byType map[typeKey]anyStore

	resources map[typeKey]anyResource

	codecs     map[string]componentCodec
	codecOrder []string
	codecByKey map[typeKey]string

	resourceCodecs     map[string]resourceCodec
	resourceCodecOrder []string
	resourceCodecByKey map[typeKey]string

	hierarchy *Hierarchy2D
	commands  Commands

	spawnSeqs    []uint64
	nextSpawnSeq uint64
	groupIndex   map[string]*groupBucket

	nextHookID        uint64
	spawnHooks        []entityHook
	spawnHookDepth    int
	spawnHooksDirty   bool
	destroyHooks      []entityHook
	destroyHookDepth  int
	destroyHooksDirty bool
	deferredHooks     []deferredHook
	deferredHead      int
	flushingHooks     bool
	queryDepth        atomic.Int32
	parDepth          atomic.Int32
	slice             Slice
	suppressHooks     bool
	clearEpoch        uint64
	destroyRemoves    []destroyRemove

	disposed       bool
	changeTick     uint64
	changes        []changeRecord
	changeTracking bool
}

func (w *World) forbidParallelMutation(op string) bool {
	if w == nil || w.parDepth.Load() == 0 {
		return false
	}
	if parPanicOnStructuralMutation {
		panic("entities: " + op + " is forbidden during parallel query; defer structural changes after the query with World.Commands")
	}
	return true
}

// ChangeKind identifies a component-store change.
type ChangeKind uint8

const (
	// ChangeAdded records a component set on an entity that did not carry one.
	ChangeAdded ChangeKind = iota + 1
	// ChangeChanged records a replaced component or a write marked by Mut or MarkChanged.
	ChangeChanged
	// ChangeRemoved records a removed component.
	ChangeRemoved
)

type changeRecord struct {
	typeKey typeKey
	entity  Entity
	kind    ChangeKind
	tick    uint64
}

// ChangeTick returns an observation point on the world's change clock and turns change recording on. It advances the clock, so every change recorded after the call carries a later tick: passing the returned value to EachChange, AddedSince, ChangedSince or RemovedSince visits exactly the changes made since the call. Scheduler.Step also advances the clock before each system. The clock never goes back, not even on Clear or Reset.
func (w *World) ChangeTick() uint64 {
	if w == nil || w.forbidParallelMutation("World.ChangeTick") {
		return 0
	}
	w.changeTracking = true
	t := w.changeTick
	w.changeTick++
	return t
}

func (w *World) recordChange(k typeKey, e Entity, kind ChangeKind) {
	if w == nil {
		return
	}
	if !w.changeTracking {
		return
	}
	if w.changeTick == 0 {
		w.changeTick = 1
	}
	w.changes = append(w.changes, changeRecord{typeKey: k, entity: e, kind: kind, tick: w.changeTick})
}

// EachChange visits component changes after since in deterministic journal order.
// The pointer is nil for removed components.
func EachChange[T any](w *World, since uint64, fn func(Entity, ChangeKind, *T) bool) {
	if w == nil || fn == nil {
		return
	}
	if !w.changeTracking {
		if w.forbidParallelMutation("EachChange") {
			return
		}
		w.changeTracking = true
	}
	s := existingStore[T](w)
	for _, change := range w.changes {
		if change.typeKey != typeKeyOf[T]() || change.tick <= since {
			continue
		}
		var value *T
		if change.kind != ChangeRemoved && s != nil {
			value, _ = s.Get(change.entity)
		}
		if !fn(change.entity, change.kind, value) {
			return
		}
	}
}

// MarkChanged records a write through a component pointer returned by Get.
func MarkChanged[T any](w *World, e Entity) {
	if w == nil || w.forbidParallelMutation("MarkChanged") {
		return
	}
	if s := existingStore[T](w); s != nil && s.Has(e) {
		w.recordChange(typeKeyOf[T](), e, ChangeChanged)
	}
}

// Mut returns a component pointer and records a changed event for it.
func Mut[T any](w *World, e Entity) (*T, bool) {
	if w == nil || w.forbidParallelMutation("Mut") {
		return nil, false
	}
	s := existingStore[T](w)
	if s == nil {
		return nil, false
	}
	v, ok := s.Get(e)
	if ok {
		w.recordChange(typeKeyOf[T](), e, ChangeChanged)
	}
	return v, ok
}

// AddedSince visits components added after since.
func AddedSince[T any](w *World, since uint64, fn func(Entity, *T) bool) {
	EachChange(w, since, func(e Entity, k ChangeKind, v *T) bool {
		if k == ChangeAdded {
			return fn(e, v)
		}
		return true
	})
}

// ChangedSince visits components changed after since.
func ChangedSince[T any](w *World, since uint64, fn func(Entity, *T) bool) {
	EachChange(w, since, func(e Entity, k ChangeKind, v *T) bool {
		if k == ChangeChanged {
			return fn(e, v)
		}
		return true
	})
}

// RemovedSince visits entities whose component was removed after since.
func RemovedSince[T any](w *World, since uint64, fn func(Entity) bool) {
	EachChange(w, since, func(e Entity, k ChangeKind, _ *T) bool {
		if k == ChangeRemoved {
			return fn(e)
		}
		return true
	})
}

// NewWorld returns an empty World ready for spawning entities and attaching components.
func NewWorld() *World {
	return &World{}
}

// Attach binds w's lifetime to cx so w.Dispose runs automatically when cx is disposed.
func (w *World) Attach(cx *core.Scope) {
	if cx == nil {
		return
	}
	cx.Cleanup(w.Dispose)
}

func nextGen(gen uint32) uint32 {
	gen++
	if gen == 0 {
		return 1
	}
	return gen
}

// advanceGen returns the next unused generation for a live slot idx that is
// being destroyed, honoring any rollback floor recorded on idx.
func (w *World) advanceGen(idx uint32) uint32 {
	gen := nextGen(w.gens[idx])
	if int(idx) < len(w.floorGens) {
		if floor := w.floorGens[idx]; floor > gen {
			gen = floor
		}
		w.floorGens[idx] = 0
	}
	return gen
}

// nextSlotGen returns the next unused generation for slot idx if that slot were dead.
func (w *World) nextSlotGen(idx int) uint32 {
	if idx >= len(w.gens) {
		return 1
	}
	gen := w.gens[idx]
	if idx < len(w.states) && w.states[idx] != slotDead {
		gen = nextGen(gen)
	} else if gen == 0 {
		gen = 1
	}
	if idx < len(w.floorGens) && w.floorGens[idx] > gen {
		gen = w.floorGens[idx]
	}
	return gen
}

// Dispose releases all entities and component storage in w and marks w as disposed.
// Calling Dispose more than once is a no-op. Dispose does not run lifecycle hooks.
func (w *World) Dispose() {
	if w == nil || w.forbidParallelMutation("World.Dispose") || w.disposed {
		return
	}
	w.Reset()
	for _, s := range w.stores {
		s.clearHooks()
	}
	w.gens = nil
	w.spawnHooks = nil
	w.spawnHooksDirty = false
	w.destroyHooks = nil
	w.destroyHooksDirty = false
	w.commands = Commands{}
	w.disposed = true
}

// Disposed reports whether w has been disposed.
func (w *World) Disposed() bool {
	return w.disposed
}

// allocSlot allocates a slot index and generation in state without updating count or running hooks.
func (w *World) allocSlot(state uint8) Entity {
	if w.disposed {
		return Zero
	}
	if n := len(w.free); n > 0 {
		idx := w.free[n-1]
		w.free = w.free[:n-1]
		w.states[idx] = state
		return makeEntity(idx, w.gens[idx])
	}
	idx := uint32(len(w.states))
	gen := uint32(1)
	if int(idx) < len(w.gens) {
		gen = w.gens[idx]
		if gen == 0 {
			gen = 1
			w.gens[idx] = 1
		}
	} else {
		w.gens = append(w.gens, 1)
	}
	w.states = append(w.states, state)
	return makeEntity(idx, gen)
}

func (w *World) reserve() Entity {
	return w.allocSlot(slotReserved)
}

func (w *World) releaseReserved(e Entity) {
	if w.disposed || e == Zero {
		return
	}
	idx := e.Index()
	if int(idx) >= len(w.states) || w.states[idx] != slotReserved || w.gens[idx] != e.Generation() {
		return
	}
	w.states[idx] = slotDead
	if int(idx) < len(w.spawnSeqs) {
		w.spawnSeqs[idx] = 0
	}
	w.gens[idx] = w.advanceGen(idx)
	w.free = append(w.free, idx)
}

func (w *World) applySpawn(e Entity, p *Prefab) {
	if w.disposed || e == Zero {
		return
	}
	idx := e.Index()
	if int(idx) >= len(w.states) || w.states[idx] != slotReserved || w.gens[idx] != e.Generation() {
		return
	}
	w.states[idx] = slotAlive
	w.assignSpawnSeq(idx)
	w.count++
	if !w.suppressHooks && len(w.spawnHooks) > 0 {
		if len(w.deferredHooks) > 0 {
			w.enqueueDeferredHook(deferredHook{kind: deferredHookSpawn, entity: e})
		} else {
			w.fireSpawnHooks(e)
		}
	}
	if p != nil {
		for _, b := range p.builders {
			if !w.Alive(e) {
				break
			}
			b.apply(w, e)
		}
	}
}

// Spawn creates a new live entity, recycling a previously destroyed slot when available.
// It returns Zero if w has been disposed.
func (w *World) Spawn() Entity {
	if w == nil || w.forbidParallelMutation("World.Spawn") {
		return Zero
	}
	e := w.allocSlot(slotAlive)
	if e == Zero {
		return Zero
	}
	w.assignSpawnSeq(e.Index())
	w.count++
	if !w.suppressHooks && len(w.spawnHooks) > 0 {
		if len(w.deferredHooks) > 0 {
			w.enqueueDeferredHook(deferredHook{kind: deferredHookSpawn, entity: e})
		} else {
			w.fireSpawnHooks(e)
		}
	}
	return e
}

// Destroy removes e and all of its components from w and returns its slot to the free list with an incremented generation.
// Destroying Zero or an entity that is not alive in w is a no-op.
// Registered OnRemove hooks run for each component on e before OnDestroy; under Hierarchy2D's RemoveCascade policy, children run their hooks before parents.
func (w *World) Destroy(e Entity) {
	if w == nil || w.forbidParallelMutation("World.Destroy") || !w.Alive(e) {
		return
	}
	policy := RemoveDetach
	if w.hierarchy != nil {
		policy = w.hierarchy.defaultPolicy
	}
	w.destroy(e, policy)
}

func (w *World) destroy(e Entity, policy RemovePolicy) {
	if w.forbidParallelMutation("World.Destroy") || !w.Alive(e) {
		return
	}
	idx := e.Index()
	w.states[idx] = slotDestroying
	w.count--
	if w.hierarchy != nil {
		w.hierarchy.prepareRemove(e, policy)
	}
	if w.disposed || int(idx) >= len(w.states) || w.states[idx] != slotDestroying || w.gens[idx] != e.Generation() {
		return
	}

	deferHooks := len(w.deferredHooks) > 0
	if !deferHooks && w.queryDepth.Load() > 0 {
		for _, s := range w.stores {
			if s.isIterating() && s.hasIndex(idx) {
				deferHooks = true
				break
			}
		}
	}

	base := len(w.destroyRemoves)
	for i := 0; i < len(w.stores); i++ {
		s := w.stores[i]
		if ok, scratchIdx := s.removeForDestroy(idx, deferHooks); ok {
			w.destroyRemoves = append(w.destroyRemoves, destroyRemove{
				store:      s,
				entity:     e,
				scratchIdx: scratchIdx,
			})
		}
	}
	end := len(w.destroyRemoves)

	if w.disposed || int(idx) >= len(w.states) || w.states[idx] != slotDestroying || w.gens[idx] != e.Generation() {
		for i := end - 1; i >= base; i-- {
			w.destroyRemoves[i].store.popRemoveScratch(w.destroyRemoves[i].scratchIdx)
			w.destroyRemoves[i] = destroyRemove{}
		}
		if base <= len(w.destroyRemoves) {
			w.destroyRemoves = w.destroyRemoves[:base]
		}
		return
	}

	w.states[idx] = slotDead
	if int(idx) < len(w.spawnSeqs) {
		w.spawnSeqs[idx] = 0
	}
	w.gens[idx] = w.advanceGen(idx)
	w.free = append(w.free, idx)

	startEpoch := w.clearEpoch
	if end > base {
		w.runDestroyRemoves(base, end, startEpoch)
	}
	if w.disposed || w.clearEpoch != startEpoch {
		return
	}
	if !w.suppressHooks && len(w.destroyHooks) > 0 {
		if deferHooks || len(w.deferredHooks) > 0 {
			w.enqueueDeferredHook(deferredHook{kind: deferredHookDestroy, entity: e})
		} else {
			w.fireDestroyHooks(e)
		}
	}
}

func (w *World) runDestroyRemoves(base, end int, startEpoch uint64) {
	defer func() {
		for i := end - 1; i >= base; i-- {
			if i < len(w.destroyRemoves) && w.destroyRemoves[i].store != nil {
				w.destroyRemoves[i].store.popRemoveScratch(w.destroyRemoves[i].scratchIdx)
				w.destroyRemoves[i] = destroyRemove{}
			}
		}
		if base <= len(w.destroyRemoves) {
			w.destroyRemoves = w.destroyRemoves[:base]
		}
	}()
	for i := base; i < end; i++ {
		if w.disposed || w.clearEpoch != startEpoch || i >= len(w.destroyRemoves) {
			break
		}
		item := w.destroyRemoves[i]
		item.store.fireRemoveScratch(item.entity, item.scratchIdx)
	}
}

// Alive reports whether e refers to a currently live entity in w.
// Reserved handles returned by Commands.Spawn are not alive until ApplyCommands runs.
func (w *World) Alive(e Entity) bool {
	if e == Zero || w.disposed {
		return false
	}
	idx := e.Index()
	if int(idx) >= len(w.states) {
		return false
	}
	return w.states[idx] == slotAlive && w.gens[idx] == e.Generation()
}

// Resolve reconstructs the entity handle for (index, generation) and reports whether it is currently live in w.
func (w *World) Resolve(index, generation uint32) (Entity, bool) {
	if w == nil {
		return Zero, false
	}
	e := MakeEntity(index, generation)
	if !w.Alive(e) {
		return Zero, false
	}
	return e, true
}

// Count returns the number of live entities in w.
func (w *World) Count() int {
	return w.count
}

// Each calls fn for every live entity in w in ascending slot-index order until fn returns false.
// Entities spawned during iteration are not visited.
func (w *World) Each(fn func(Entity) bool) {
	if w.count == 0 || w.disposed {
		return
	}
	// Entities spawned during iteration are not visited: the bound is the
	// live set as it stood when Each began.
	limit := len(w.states)
	for i := 0; i < limit; i++ {
		if w.states[i] != slotAlive {
			continue
		}
		if !fn(makeEntity(uint32(i), w.gens[i])) {
			return
		}
	}
}

// Clear removes all live entities and their components while preserving slot generations, allocated capacities, typed world resources, registered codecs and registered hooks for zero-allocation reuse.
// All entity handles (including reserved command handles) issued before Clear become stale, pending commands are discarded, and Clear does not run hooks.
func (w *World) Clear() {
	if w == nil || w.forbidParallelMutation("World.Clear") || w.disposed {
		return
	}
	w.clearEpoch++
	w.commands.clear()
	w.clearDeferredHooks()
	if len(w.destroyRemoves) > 0 {
		clear(w.destroyRemoves)
		w.destroyRemoves = w.destroyRemoves[:0]
	}
	if w.hierarchy != nil {
		w.hierarchy.clear()
	}
	w.clearGroups()
	for _, s := range w.stores {
		s.clear()
	}
	w.free = w.free[:0]
	for i := len(w.states) - 1; i >= 0; i-- {
		if w.states[i] != slotDead {
			w.states[i] = slotDead
			w.gens[i] = w.advanceGen(uint32(i))
		}
		w.free = append(w.free, uint32(i))
	}
	w.floorGens = nil
	w.count = 0
	w.changes = w.changes[:0]
}

// Reset removes all entities and typed world resources and releases component and active entity backing storage while keeping bumped slot generations (so stale handles never alias newly spawned entities), registered codecs and registered hooks intact.
// Pending commands are discarded and Reset does not run hooks.
func (w *World) Reset() {
	if w == nil || w.forbidParallelMutation("World.Reset") || w.disposed {
		return
	}
	w.clearEpoch++
	w.commands.reset()
	w.resetDeferredHooks()
	w.destroyRemoves = nil
	if w.hierarchy != nil {
		w.hierarchy.reset()
	}
	w.resetGroups()
	for _, s := range w.stores {
		s.reset()
	}
	w.resources = nil
	if len(w.gens) > 0 {
		for i := 0; i < len(w.states); i++ {
			if w.states[i] != slotDead {
				w.gens[i] = w.advanceGen(uint32(i))
			}
		}
		if cap(w.gens) > len(w.gens) {
			trimmed := make([]uint32, len(w.gens))
			copy(trimmed, w.gens)
			w.gens = trimmed
		}
	}
	w.states = nil
	w.free = nil
	w.floorGens = nil
	w.count = 0
	w.changes = w.changes[:0]
}
