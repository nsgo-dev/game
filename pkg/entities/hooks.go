package entities

type entityHook struct {
	id uint64
	fn func(Entity)
}

type componentHook[T any] struct {
	id uint64
	fn func(Entity, *T)
}

type deferredHookKind uint8

const (
	deferredHookSpawn deferredHookKind = iota + 1
	deferredHookDestroy
	deferredHookAdd
	deferredHookRemove
)

type deferredHook struct {
	kind   deferredHookKind
	entity Entity
	store  anyStore
	valIdx int
}

type destroyRemove struct {
	store      anyStore
	entity     Entity
	scratchIdx int
}

// OnSpawn registers fn to run in registration order whenever an entity becomes alive via World.Spawn, Prefab.Spawn, or a deferred Commands.Spawn applied by ApplyCommands.
// It returns an idempotent function that unregisters the hook. Clear, Reset, Restore and Dispose do not run hooks.
func (w *World) OnSpawn(fn func(Entity)) (remove func()) {
	if w == nil || w.forbidParallelMutation("World.OnSpawn") || w.disposed || fn == nil {
		return func() {}
	}
	w.nextHookID++
	id := w.nextHookID
	w.spawnHooks = append(w.spawnHooks, entityHook{id: id, fn: fn})
	removed := false
	return func() {
		if w.forbidParallelMutation("World.OnSpawn.remove") {
			return
		}
		if removed {
			return
		}
		removed = true
		w.removeSpawnHook(id)
	}
}

// OnDestroy registers fn to run in registration order whenever a live entity is destroyed, after OnRemove hooks for each of its components have run.
// Under Hierarchy2D's RemoveCascade policy, children run their OnRemove and OnDestroy hooks before their parents.
// It returns an idempotent function that unregisters the hook. Clear, Reset, Restore and Dispose do not run hooks.
func (w *World) OnDestroy(fn func(Entity)) (remove func()) {
	if w == nil || w.forbidParallelMutation("World.OnDestroy") || w.disposed || fn == nil {
		return func() {}
	}
	w.nextHookID++
	id := w.nextHookID
	w.destroyHooks = append(w.destroyHooks, entityHook{id: id, fn: fn})
	removed := false
	return func() {
		if w.forbidParallelMutation("World.OnDestroy.remove") {
			return
		}
		if removed {
			return
		}
		removed = true
		w.removeDestroyHook(id)
	}
}

// OnAdd registers fn to run in registration order whenever component T is added to an entity that did not already carry T.
// Replacing an existing T with Set does not invoke OnAdd. Hooks never run while Store[T] is being queried; if a component is added during a query of the same store, the hook runs as soon as the query exits.
// It returns an idempotent function that unregisters the hook. Clear, Reset, Restore and Dispose do not run hooks.
func OnAdd[T any](w *World, fn func(Entity, *T)) (remove func()) {
	if w == nil || w.forbidParallelMutation("OnAdd") || w.disposed || fn == nil {
		return func() {}
	}
	s := ensureStore[T](w)
	w.nextHookID++
	id := w.nextHookID
	s.addHooks = append(s.addHooks, componentHook[T]{id: id, fn: fn})
	removed := false
	return func() {
		if w.forbidParallelMutation("OnAdd.remove") {
			return
		}
		if removed {
			return
		}
		removed = true
		s.removeAddHook(id)
	}
}

// OnRemove registers fn to run in registration order whenever component T is removed from an entity via Remove or World.Destroy.
// During World.Destroy, OnRemove runs for each component before OnDestroy. Hooks never run while Store[T] is being queried; if a component is removed during a query of the same store, the hook runs as soon as the query exits.
// It returns an idempotent function that unregisters the hook. Clear, Reset, Restore and Dispose do not run hooks.
func OnRemove[T any](w *World, fn func(Entity, *T)) (remove func()) {
	if w == nil || w.forbidParallelMutation("OnRemove") || w.disposed || fn == nil {
		return func() {}
	}
	s := ensureStore[T](w)
	w.nextHookID++
	id := w.nextHookID
	s.removeHooks = append(s.removeHooks, componentHook[T]{id: id, fn: fn})
	removed := false
	return func() {
		if w.forbidParallelMutation("OnRemove.remove") {
			return
		}
		if removed {
			return
		}
		removed = true
		s.removeRemoveHook(id)
	}
}

func (w *World) removeSpawnHook(id uint64) {
	for i := range w.spawnHooks {
		if w.spawnHooks[i].id == id {
			if w.spawnHookDepth > 0 {
				w.spawnHooks[i].fn = nil
				w.spawnHooksDirty = true
			} else {
				copy(w.spawnHooks[i:], w.spawnHooks[i+1:])
				w.spawnHooks[len(w.spawnHooks)-1] = entityHook{}
				w.spawnHooks = w.spawnHooks[:len(w.spawnHooks)-1]
			}
			return
		}
	}
}

func (w *World) removeDestroyHook(id uint64) {
	for i := range w.destroyHooks {
		if w.destroyHooks[i].id == id {
			if w.destroyHookDepth > 0 {
				w.destroyHooks[i].fn = nil
				w.destroyHooksDirty = true
			} else {
				copy(w.destroyHooks[i:], w.destroyHooks[i+1:])
				w.destroyHooks[len(w.destroyHooks)-1] = entityHook{}
				w.destroyHooks = w.destroyHooks[:len(w.destroyHooks)-1]
			}
			return
		}
	}
}

func (w *World) fireSpawnHooks(e Entity) {
	n := len(w.spawnHooks)
	if n == 0 || w.suppressHooks || w.disposed {
		return
	}
	startEpoch := w.clearEpoch
	w.spawnHookDepth++
	defer func() {
		w.spawnHookDepth--
		if w.spawnHookDepth == 0 && w.spawnHooksDirty {
			w.compactSpawnHooks()
		}
	}()
	for i := 0; i < n; i++ {
		if w.disposed || w.clearEpoch != startEpoch || i >= len(w.spawnHooks) {
			return
		}
		if fn := w.spawnHooks[i].fn; fn != nil {
			fn(e)
		}
	}
}

func (w *World) fireDestroyHooks(e Entity) {
	n := len(w.destroyHooks)
	if n == 0 || w.suppressHooks || w.disposed {
		return
	}
	startEpoch := w.clearEpoch
	w.destroyHookDepth++
	defer func() {
		w.destroyHookDepth--
		if w.destroyHookDepth == 0 && w.destroyHooksDirty {
			w.compactDestroyHooks()
		}
	}()
	for i := 0; i < n; i++ {
		if w.disposed || w.clearEpoch != startEpoch || i >= len(w.destroyHooks) {
			return
		}
		if fn := w.destroyHooks[i].fn; fn != nil {
			fn(e)
		}
	}
}

func (w *World) compactSpawnHooks() {
	dst := 0
	for i := range w.spawnHooks {
		if w.spawnHooks[i].fn != nil {
			w.spawnHooks[dst] = w.spawnHooks[i]
			dst++
		}
	}
	clear(w.spawnHooks[dst:])
	w.spawnHooks = w.spawnHooks[:dst]
	w.spawnHooksDirty = false
}

func (w *World) compactDestroyHooks() {
	dst := 0
	for i := range w.destroyHooks {
		if w.destroyHooks[i].fn != nil {
			w.destroyHooks[dst] = w.destroyHooks[i]
			dst++
		}
	}
	clear(w.destroyHooks[dst:])
	w.destroyHooks = w.destroyHooks[:dst]
	w.destroyHooksDirty = false
}

func (w *World) enqueueDeferredHook(h deferredHook) {
	w.deferredHooks = append(w.deferredHooks, h)
}

func (w *World) flushDeferredHooks() {
	if w.flushingHooks || len(w.deferredHooks) == 0 {
		return
	}
	w.flushingHooks = true
	normalReturn := false
	defer func() {
		w.flushingHooks = false
		if !normalReturn || w.deferredHead >= len(w.deferredHooks) {
			w.clearDeferredHooks()
		}
	}()
	for w.deferredHead < len(w.deferredHooks) {
		if w.disposed {
			w.clearDeferredHooks()
			normalReturn = true
			return
		}
		h := w.deferredHooks[w.deferredHead]
		if h.store != nil && h.store.isIterating() {
			normalReturn = true
			return
		}
		if h.kind == deferredHookDestroy && w.queryDepth.Load() > 0 {
			normalReturn = true
			return
		}
		w.deferredHooks[w.deferredHead] = deferredHook{}
		w.deferredHead++
		if w.suppressHooks {
			continue
		}
		switch h.kind {
		case deferredHookSpawn:
			w.fireSpawnHooks(h.entity)
		case deferredHookDestroy:
			w.fireDestroyHooks(h.entity)
		case deferredHookAdd:
			h.store.fireDeferredAdd(h.entity, h.valIdx)
		case deferredHookRemove:
			h.store.fireDeferredRemove(h.entity, h.valIdx)
		}
	}
	normalReturn = true
}

func (w *World) clearDeferredHooks() {
	if len(w.deferredHooks) > 0 {
		clear(w.deferredHooks)
		w.deferredHooks = w.deferredHooks[:0]
	}
	w.deferredHead = 0
	for _, s := range w.stores {
		s.clearDeferred()
	}
}

func (w *World) resetDeferredHooks() {
	w.deferredHooks = nil
	w.deferredHead = 0
	for _, s := range w.stores {
		s.resetDeferred()
	}
}
