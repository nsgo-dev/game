package entities

import (
	"cmp"
	"slices"
)

// Groups is the component carrying an entity's group memberships in sorted order.
//
// Manage membership through World.AddToGroup and World.RemoveFromGroup, or by
// attaching, replacing, or removing Groups through Set, Store.Set, and Remove;
// the World keeps its per-group spawn-order index in sync automatically.
type Groups struct {
	Names []string `json:"names,omitempty"`
}

// Has reports whether g contains group.
func (g Groups) Has(group string) bool {
	return group != "" && slices.Contains(g.Names, group)
}

type groupBucket struct {
	entities   []Entity // sorted by spawnSeq; tombstones are Zero while iterDepth > 0
	seqs       []uint64 // parallel strictly increasing spawnSeq; preserved on tombstone so binary search stays valid
	pendingAdd []Entity // append-only entities added while iterDepth > 0 that cannot append to entities (Zero if removed while iterating)
	iterDepth  int
	dirty      bool
	live       int
}

type pendingGroupEntry struct {
	entity Entity
	idx    int
	seq    uint64
}

func (w *World) assignSpawnSeq(idx uint32) {
	w.nextSpawnSeq++
	i := int(idx)
	if i >= len(w.spawnSeqs) {
		need := i + 1
		if need <= cap(w.spawnSeqs) {
			old := len(w.spawnSeqs)
			w.spawnSeqs = w.spawnSeqs[:need]
			clear(w.spawnSeqs[old:need])
		} else {
			nextCap := max(need, len(w.spawnSeqs)*2)
			grown := make([]uint64, need, nextCap)
			copy(grown, w.spawnSeqs)
			w.spawnSeqs = grown
		}
	}
	w.spawnSeqs[i] = w.nextSpawnSeq
}

func (w *World) entitySpawnSeq(e Entity) uint64 {
	i := int(e.Index())
	if i >= len(w.spawnSeqs) {
		return 0
	}
	return w.spawnSeqs[i]
}

// AddToGroup adds live entity e to group and updates w's group index.
// It is a no-op if w is nil or disposed, e is not alive, group is empty, or e is already in group.
func (w *World) AddToGroup(e Entity, group string) {
	if w == nil || w.forbidParallelMutation("World.AddToGroup") || w.disposed || !w.Alive(e) || group == "" {
		return
	}
	s := ensureStore[Groups](w)
	if g, ok := s.Get(e); ok {
		pos, found := slices.BinarySearch(g.Names, group)
		if found {
			return
		}
		g.Names = append(g.Names, "")
		copy(g.Names[pos+1:], g.Names[pos:])
		g.Names[pos] = group
		w.groupIndexAdd(e, group)
		w.recordChange(s.key(), e, ChangeChanged)
		return
	}
	s.attachInitialGroups(e, []string{group})
}

// RemoveFromGroup removes live entity e from group and updates w's group index.
// It is a no-op if w is nil or disposed, e is not alive, group is empty, or e is not in group.
func (w *World) RemoveFromGroup(e Entity, group string) {
	if w == nil || w.forbidParallelMutation("World.RemoveFromGroup") || w.disposed || !w.Alive(e) || group == "" {
		return
	}
	s := existingStore[Groups](w)
	if s == nil {
		return
	}
	g, ok := s.Get(e)
	if !ok {
		return
	}
	pos, found := slices.BinarySearch(g.Names, group)
	if !found {
		return
	}
	copy(g.Names[pos:], g.Names[pos+1:])
	g.Names[len(g.Names)-1] = ""
	g.Names = g.Names[:len(g.Names)-1]
	w.groupIndexRemove(e, group)
	w.recordChange(s.key(), e, ChangeChanged)
}

// InGroup calls fn for every live entity currently in group in deterministic spawn order
// until fn returns false.
//
// Group membership is indexed so InGroup visits only members of group without scanning
// all entities, and steady-state iteration allocates nothing. Destroying or removing
// entities from group during fn is safe; entities added to group during fn are not
// visited by the in-progress call.
func (w *World) InGroup(group string, fn func(Entity) bool) {
	if w == nil || w.disposed || group == "" || fn == nil || len(w.groupIndex) == 0 {
		return
	}
	b := w.groupIndex[group]
	if b == nil || b.live == 0 {
		return
	}
	startEpoch := w.clearEpoch
	limit := len(b.entities)
	pendLimit := len(b.pendingAdd)
	if w.parDepth.Load() == 0 {
		b.iterDepth++
		defer func() {
			if w.disposed || w.clearEpoch != startEpoch {
				return
			}
			b.iterDepth--
			if b.iterDepth == 0 && b.dirty {
				w.compactGroupBucket(b)
			}
		}()
	}

	if pendLimit == 0 {
		for i := 0; i < limit; i++ {
			if w.disposed || w.clearEpoch != startEpoch {
				return
			}
			e := b.entities[i]
			if e == Zero {
				continue
			}
			if !fn(e) {
				return
			}
		}
		return
	}

	// Merge-walk b.entities[:limit] and a sorted view of live entries in
	// b.pendingAdd[:pendLimit] in spawnSeq order when a nested InGroup starts
	// while pendingAdd holds entries. Because pendingAdd is append-only while
	// iterDepth > 0, each entry keeps its index idx so removals/destroys during
	// the nested callback are observed via b.pendingAdd[idx] == Zero.
	pend := make([]pendingGroupEntry, 0, pendLimit)
	for k := 0; k < pendLimit; k++ {
		if pe := b.pendingAdd[k]; pe != Zero {
			pend = append(pend, pendingGroupEntry{
				entity: pe,
				idx:    k,
				seq:    w.entitySpawnSeq(pe),
			})
		}
	}
	slices.SortFunc(pend, func(a, b pendingGroupEntry) int {
		return cmp.Compare(a.seq, b.seq)
	})
	i, j := 0, 0
	for i < limit || j < len(pend) {
		if w.disposed || w.clearEpoch != startEpoch {
			return
		}
		for i < limit && b.entities[i] == Zero {
			i++
		}
		for j < len(pend) && b.pendingAdd[pend[j].idx] == Zero {
			j++
		}
		if i >= limit && j >= len(pend) {
			return
		}
		var e Entity
		switch {
		case j >= len(pend):
			e = b.entities[i]
			i++
		case i >= limit:
			e = pend[j].entity
			j++
		default:
			if b.seqs[i] <= pend[j].seq {
				e = b.entities[i]
				i++
			} else {
				e = pend[j].entity
				j++
			}
		}
		if !fn(e) {
			return
		}
	}
}

// FirstInGroup returns the first live entity in group in deterministic spawn order and true,
// or (Zero, false) if group has no members.
func (w *World) FirstInGroup(group string) (Entity, bool) {
	if w == nil || w.disposed || group == "" || len(w.groupIndex) == 0 {
		return Zero, false
	}
	b := w.groupIndex[group]
	if b == nil || b.live == 0 {
		return Zero, false
	}
	var best Entity
	var bestSeq uint64
	for i, e := range b.entities {
		if e != Zero {
			best = e
			bestSeq = b.seqs[i]
			break
		}
	}
	for _, e := range b.pendingAdd {
		if e == Zero {
			continue
		}
		seq := w.entitySpawnSeq(e)
		if best == Zero || seq < bestSeq {
			best = e
			bestSeq = seq
		}
	}
	if best == Zero {
		return Zero, false
	}
	return best, true
}

func (s *Store[T]) attachInitialGroups(e Entity, names []string) {
	gs := any(s).(*Store[Groups])
	idx := int(e.Index())
	if idx >= len(gs.sparse) {
		need := idx + 1
		if need <= cap(gs.sparse) {
			old := len(gs.sparse)
			gs.sparse = gs.sparse[:need]
			clear(gs.sparse[old:need])
		} else {
			nextCap := max(need, len(gs.sparse)*2)
			grown := make([]int32, need, nextCap)
			copy(grown, gs.sparse)
			gs.sparse = grown
		}
	}
	v := Groups{Names: names}
	d := len(gs.dense)
	gs.dense = append(gs.dense, e)
	gs.values = append(gs.values, v)
	gs.sparse[idx] = int32(d + 1)
	for _, name := range names {
		gs.world.groupIndexAdd(e, name)
	}
	gs.world.recordChange(gs.key(), e, ChangeAdded)
	if !gs.world.suppressHooks && len(gs.addHooks) > 0 {
		if gs.iterDepth.Load() > 0 || len(gs.world.deferredHooks) > 0 {
			valIdx := len(gs.deferredAdds)
			gs.deferredAdds = append(gs.deferredAdds, v)
			gs.world.enqueueDeferredHook(deferredHook{
				kind:   deferredHookAdd,
				entity: e,
				store:  gs,
				valIdx: valIdx,
			})
		} else {
			gs.fireAddHooks(e)
		}
	}
}

func syncNewGroups(gs *Store[Groups], e Entity, d int) {
	norm := normalizeGroupNames(gs.values[d].Names)
	gs.values[d].Names = norm
	for _, name := range norm {
		gs.world.groupIndexAdd(e, name)
	}
}

func syncReplaceGroups(gs *Store[Groups], e Entity, oldNames []string, d int) {
	newNames := normalizeGroupNames(gs.values[d].Names)
	gs.values[d].Names = newNames
	// Both oldNames and newNames are sorted and deduplicated.
	i, j := 0, 0
	for i < len(oldNames) && j < len(newNames) {
		switch {
		case oldNames[i] == newNames[j]:
			i++
			j++
		case oldNames[i] < newNames[j]:
			gs.world.groupIndexRemove(e, oldNames[i])
			i++
		default:
			gs.world.groupIndexAdd(e, newNames[j])
			j++
		}
	}
	for ; i < len(oldNames); i++ {
		gs.world.groupIndexRemove(e, oldNames[i])
	}
	for ; j < len(newNames); j++ {
		gs.world.groupIndexAdd(e, newNames[j])
	}
}

func normalizeGroupNames(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, name := range in {
		if name != "" {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (w *World) groupIndexAdd(e Entity, group string) {
	if group == "" {
		return
	}
	seq := w.entitySpawnSeq(e)
	if w.groupIndex == nil {
		w.groupIndex = make(map[string]*groupBucket)
	}
	b := w.groupIndex[group]
	if b == nil {
		b = &groupBucket{}
		w.groupIndex[group] = b
	}
	n := len(b.seqs)
	if n == 0 || seq > b.seqs[n-1] {
		// Fast path: O(1) append in spawn order (safe even while iterDepth > 0, since loops stop at limit).
		b.entities = append(b.entities, e)
		b.seqs = append(b.seqs, seq)
		b.live++
		return
	}
	pos, found := slices.BinarySearch(b.seqs, seq)
	if found {
		if b.entities[pos] == e {
			return
		}
		if b.entities[pos] != Zero {
			return
		}
		if b.iterDepth == 0 {
			b.entities[pos] = e
			b.live++
			return
		}
		// While iterDepth > 0, keep the tombstone in b.entities so an entity removed
		// and re-added during iteration is not visited by the in-progress call.
	}
	if b.iterDepth > 0 {
		// Append-only while iterDepth > 0 so active nested loops over b.pendingAdd[:pendLimit]
		// never see indices shift.
		for _, pe := range b.pendingAdd {
			if pe == e {
				return
			}
		}
		b.pendingAdd = append(b.pendingAdd, e)
		b.live++
		b.dirty = true
		return
	}
	b.entities = append(b.entities, Zero)
	b.seqs = append(b.seqs, 0)
	copy(b.entities[pos+1:], b.entities[pos:])
	copy(b.seqs[pos+1:], b.seqs[pos:])
	b.entities[pos] = e
	b.seqs[pos] = seq
	b.live++
}

func (w *World) groupIndexRemove(e Entity, group string) {
	if group == "" || len(w.groupIndex) == 0 {
		return
	}
	b := w.groupIndex[group]
	if b == nil || b.live == 0 {
		return
	}
	for k, pe := range b.pendingAdd {
		if pe == e {
			if b.iterDepth > 0 {
				b.pendingAdd[k] = Zero
				b.dirty = true
			} else {
				copy(b.pendingAdd[k:], b.pendingAdd[k+1:])
				b.pendingAdd = b.pendingAdd[:len(b.pendingAdd)-1]
			}
			b.live--
			return
		}
	}
	seq := w.entitySpawnSeq(e)
	pos, found := slices.BinarySearch(b.seqs, seq)
	if !found || b.entities[pos] != e {
		return
	}
	if b.iterDepth > 0 {
		b.entities[pos] = Zero
		b.live--
		b.dirty = true
		return
	}
	copy(b.entities[pos:], b.entities[pos+1:])
	copy(b.seqs[pos:], b.seqs[pos+1:])
	last := len(b.entities) - 1
	b.entities[last] = Zero
	b.seqs[last] = 0
	b.entities = b.entities[:last]
	b.seqs = b.seqs[:last]
	b.live--
}

func (w *World) groupIndexRemoveAll(e Entity, names []string) {
	for _, name := range names {
		w.groupIndexRemove(e, name)
	}
}

func (w *World) compactGroupBucket(b *groupBucket) {
	dst := 0
	for i, e := range b.entities {
		if e != Zero {
			b.entities[dst] = e
			b.seqs[dst] = b.seqs[i]
			dst++
		}
	}
	clear(b.entities[dst:])
	clear(b.seqs[dst:])
	b.entities = b.entities[:dst]
	b.seqs = b.seqs[:dst]

	if len(b.pendingAdd) > 0 {
		for _, e := range b.pendingAdd {
			if e == Zero {
				continue
			}
			seq := w.entitySpawnSeq(e)
			n := len(b.seqs)
			if n == 0 || seq > b.seqs[n-1] {
				b.entities = append(b.entities, e)
				b.seqs = append(b.seqs, seq)
				continue
			}
			pos, found := slices.BinarySearch(b.seqs, seq)
			if found {
				b.entities[pos] = e
				continue
			}
			b.entities = append(b.entities, Zero)
			b.seqs = append(b.seqs, 0)
			copy(b.entities[pos+1:], b.entities[pos:])
			copy(b.seqs[pos+1:], b.seqs[pos:])
			b.entities[pos] = e
			b.seqs[pos] = seq
		}
		clear(b.pendingAdd)
		b.pendingAdd = b.pendingAdd[:0]
	}
	b.dirty = false
}

func (w *World) clearGroups() {
	for _, b := range w.groupIndex {
		clear(b.entities)
		clear(b.seqs)
		clear(b.pendingAdd)
		b.entities = b.entities[:0]
		b.seqs = b.seqs[:0]
		b.pendingAdd = b.pendingAdd[:0]
		b.iterDepth = 0
		b.dirty = false
		b.live = 0
	}
	clear(w.spawnSeqs)
}

func (w *World) resetGroups() {
	w.groupIndex = nil
	w.spawnSeqs = nil
}
