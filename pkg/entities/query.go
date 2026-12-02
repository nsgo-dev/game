package entities

//go:generate go -C ../../tools run ./entitiesgen

// Each1 visits every live entity in w carrying component A in deterministic dense order until fn returns false.
// It performs no reflection and zero heap allocations.
//
// The component pointers are valid only during the callback and only until the callback adds a component of a type it is iterating (to any entity): that can grow the store and move its values, so a write through an older pointer would be lost. Read or write through the pointers first, or collect entities and add components after Each returns.
func Each1[A any](w *World, fn func(Entity, *A) bool) {
	sa := existingStore[A](w)
	if sa == nil || len(sa.dense) == 0 {
		return
	}
	sa.Each(fn)
}

// Each1Without visits entities carrying A but skips any that also carry X.
// It keeps the allocation-free dense iteration and deterministic order of Each1.
func Each1Without[A, X any](w *World, fn func(Entity, *A) bool) {
	sa := existingStore[A](w)
	if sa == nil || len(sa.dense) == 0 {
		return
	}
	sx := existingStore[X](w)
	sa.iterDepth.Add(1)
	if sx != nil {
		sx.iterDepth.Add(1)
	}
	w.queryDepth.Add(1)
	defer func() {
		sa.iterDepth.Add(-1)
		if sx != nil {
			sx.iterDepth.Add(-1)
		}
		w.queryDepth.Add(-1)
		if w.parDepth.Load() == 0 && len(w.deferredHooks) > 0 {
			w.flushDeferredHooks()
		}
	}()
	for i := 0; i < len(sa.dense); {
		e := sa.dense[i]
		if sx == nil {
			if !fn(e, &sa.values[i]) {
				return
			}
		} else if _, ok := sx.denseIndex(e); !ok {
			if !fn(e, &sa.values[i]) {
				return
			}
		}
		if i < len(sa.dense) && sa.dense[i] == e {
			i++
		}
	}
}

// Each2 visits every live entity in w carrying both A and B until fn returns false.
// It drives iteration from the smaller sparse set and checks membership in the other in O(1) time, with deterministic order, no reflection and zero heap allocations.
//
// A callback may destroy the entity it was handed, but must not add or remove other entities/components of the queried stores; use World.Commands to defer structural changes safely.
//
// The component pointers are valid only during the callback and only until the callback adds a component of a type it is iterating (to any entity): that can grow the store and move its values, so a write through an older pointer would be lost. Read or write through the pointers first, or use World.Commands.
func Each2[A, B any](w *World, fn func(Entity, *A, *B) bool) {
	sa := existingStore[A](w)
	if sa == nil || len(sa.dense) == 0 {
		return
	}
	sb := existingStore[B](w)
	if sb == nil || len(sb.dense) == 0 {
		return
	}
	sa.iterDepth.Add(1)
	sb.iterDepth.Add(1)
	w.queryDepth.Add(1)
	defer func() {
		sa.iterDepth.Add(-1)
		sb.iterDepth.Add(-1)
		w.queryDepth.Add(-1)
		if w.parDepth.Load() == 0 && len(w.deferredHooks) > 0 {
			w.flushDeferredHooks()
		}
	}()
	if len(sa.dense) <= len(sb.dense) {
		for i := 0; i < len(sa.dense); {
			e := sa.dense[i]
			if jb, ok := sb.denseIndex(e); ok {
				if !fn(e, &sa.values[i], &sb.values[jb]) {
					return
				}
			}
			if i < len(sa.dense) && sa.dense[i] == e {
				i++
			}
		}
		return
	}
	for i := 0; i < len(sb.dense); {
		e := sb.dense[i]
		if ja, ok := sa.denseIndex(e); ok {
			if !fn(e, &sa.values[ja], &sb.values[i]) {
				return
			}
		}
		if i < len(sb.dense) && sb.dense[i] == e {
			i++
		}
	}
}

// Each2Without visits entities carrying both A and B, skipping any that also carry the exclusion component X.
// It drives iteration from the smaller included sparse set, keeps the deterministic order of Each2, and performs no reflection and zero heap allocations, matching the exclusion contract of Each1Without.
//
// A callback may destroy the entity it was handed, but must not add or remove other entities/components of the queried stores; use World.Commands to defer structural changes safely.
func Each2Without[A, B, X any](w *World, fn func(Entity, *A, *B) bool) {
	sa := existingStore[A](w)
	if sa == nil || len(sa.dense) == 0 {
		return
	}
	sb := existingStore[B](w)
	if sb == nil || len(sb.dense) == 0 {
		return
	}
	sx := existingStore[X](w)
	sa.iterDepth.Add(1)
	sb.iterDepth.Add(1)
	if sx != nil {
		sx.iterDepth.Add(1)
	}
	w.queryDepth.Add(1)
	defer func() {
		sa.iterDepth.Add(-1)
		sb.iterDepth.Add(-1)
		if sx != nil {
			sx.iterDepth.Add(-1)
		}
		w.queryDepth.Add(-1)
		if w.parDepth.Load() == 0 && len(w.deferredHooks) > 0 {
			w.flushDeferredHooks()
		}
	}()
	if len(sa.dense) <= len(sb.dense) {
		for i := 0; i < len(sa.dense); {
			e := sa.dense[i]
			if jb, ok := sb.denseIndex(e); ok && (sx == nil || !sx.Has(e)) {
				if !fn(e, &sa.values[i], &sb.values[jb]) {
					return
				}
			}
			if i < len(sa.dense) && sa.dense[i] == e {
				i++
			}
		}
		return
	}
	for i := 0; i < len(sb.dense); {
		e := sb.dense[i]
		if ja, ok := sa.denseIndex(e); ok && (sx == nil || !sx.Has(e)) {
			if !fn(e, &sa.values[ja], &sb.values[i]) {
				return
			}
		}
		if i < len(sb.dense) && sb.dense[i] == e {
			i++
		}
	}
}

// Each3 visits every live entity in w carrying A, B and C until fn returns false.
// It drives iteration from the smallest of the three sparse sets and checks membership in the other two in O(1) time, with deterministic order, no reflection and zero heap allocations.
//
// The component pointers are valid only during the callback and only until the callback adds a component of a type it is iterating (to any entity): that can grow the store and move its values, so a write through an older pointer would be lost. Read or write through the pointers first, or use World.Commands.
func Each3[A, B, C any](w *World, fn func(Entity, *A, *B, *C) bool) {
	sa := existingStore[A](w)
	if sa == nil || len(sa.dense) == 0 {
		return
	}
	sb := existingStore[B](w)
	if sb == nil || len(sb.dense) == 0 {
		return
	}
	sc := existingStore[C](w)
	if sc == nil || len(sc.dense) == 0 {
		return
	}
	sa.iterDepth.Add(1)
	sb.iterDepth.Add(1)
	sc.iterDepth.Add(1)
	w.queryDepth.Add(1)
	defer func() {
		sa.iterDepth.Add(-1)
		sb.iterDepth.Add(-1)
		sc.iterDepth.Add(-1)
		w.queryDepth.Add(-1)
		if w.parDepth.Load() == 0 && len(w.deferredHooks) > 0 {
			w.flushDeferredHooks()
		}
	}()
	if len(sa.dense) <= len(sb.dense) && len(sa.dense) <= len(sc.dense) {
		for i := 0; i < len(sa.dense); {
			e := sa.dense[i]
			if jb, ok := sb.denseIndex(e); ok {
				if jc, ok := sc.denseIndex(e); ok {
					if !fn(e, &sa.values[i], &sb.values[jb], &sc.values[jc]) {
						return
					}
				}
			}
			if i < len(sa.dense) && sa.dense[i] == e {
				i++
			}
		}
		return
	}
	if len(sb.dense) <= len(sc.dense) {
		for i := 0; i < len(sb.dense); {
			e := sb.dense[i]
			if ja, ok := sa.denseIndex(e); ok {
				if jc, ok := sc.denseIndex(e); ok {
					if !fn(e, &sa.values[ja], &sb.values[i], &sc.values[jc]) {
						return
					}
				}
			}
			if i < len(sb.dense) && sb.dense[i] == e {
				i++
			}
		}
		return
	}
	for i := 0; i < len(sc.dense); {
		e := sc.dense[i]
		if ja, ok := sa.denseIndex(e); ok {
			if jb, ok := sb.denseIndex(e); ok {
				if !fn(e, &sa.values[ja], &sb.values[jb], &sc.values[i]) {
					return
				}
			}
		}
		if i < len(sc.dense) && sc.dense[i] == e {
			i++
		}
	}
}

// Each3Without visits entities carrying A, B and C, skipping any that also carry the exclusion component X.
// It drives iteration from the smallest included sparse set, keeps the deterministic order of Each3, and performs no reflection and zero heap allocations.
//
// A callback may destroy the entity it was handed, but must not add or remove other entities/components of the queried stores; use World.Commands to defer structural changes safely.
func Each3Without[A, B, C, X any](w *World, fn func(Entity, *A, *B, *C) bool) {
	sa := existingStore[A](w)
	if sa == nil || len(sa.dense) == 0 {
		return
	}
	sb := existingStore[B](w)
	if sb == nil || len(sb.dense) == 0 {
		return
	}
	sc := existingStore[C](w)
	if sc == nil || len(sc.dense) == 0 {
		return
	}
	sx := existingStore[X](w)
	sa.iterDepth.Add(1)
	sb.iterDepth.Add(1)
	sc.iterDepth.Add(1)
	if sx != nil {
		sx.iterDepth.Add(1)
	}
	w.queryDepth.Add(1)
	defer func() {
		sa.iterDepth.Add(-1)
		sb.iterDepth.Add(-1)
		sc.iterDepth.Add(-1)
		if sx != nil {
			sx.iterDepth.Add(-1)
		}
		w.queryDepth.Add(-1)
		if w.parDepth.Load() == 0 && len(w.deferredHooks) > 0 {
			w.flushDeferredHooks()
		}
	}()
	if len(sa.dense) <= len(sb.dense) && len(sa.dense) <= len(sc.dense) {
		for i := 0; i < len(sa.dense); {
			e := sa.dense[i]
			if jb, ok := sb.denseIndex(e); ok {
				if jc, ok := sc.denseIndex(e); ok && (sx == nil || !sx.Has(e)) {
					if !fn(e, &sa.values[i], &sb.values[jb], &sc.values[jc]) {
						return
					}
				}
			}
			if i < len(sa.dense) && sa.dense[i] == e {
				i++
			}
		}
		return
	}
	if len(sb.dense) <= len(sc.dense) {
		for i := 0; i < len(sb.dense); {
			e := sb.dense[i]
			if ja, ok := sa.denseIndex(e); ok {
				if jc, ok := sc.denseIndex(e); ok && (sx == nil || !sx.Has(e)) {
					if !fn(e, &sa.values[ja], &sb.values[i], &sc.values[jc]) {
						return
					}
				}
			}
			if i < len(sb.dense) && sb.dense[i] == e {
				i++
			}
		}
		return
	}
	for i := 0; i < len(sc.dense); {
		e := sc.dense[i]
		if ja, ok := sa.denseIndex(e); ok {
			if jb, ok := sb.denseIndex(e); ok && (sx == nil || !sx.Has(e)) {
				if !fn(e, &sa.values[ja], &sb.values[jb], &sc.values[i]) {
					return
				}
			}
		}
		if i < len(sc.dense) && sc.dense[i] == e {
			i++
		}
	}
}
