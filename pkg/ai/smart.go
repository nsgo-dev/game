package ai

import (
	"slices"
	"sort"
)

// SmartSlot is one interaction point on a SmartObject, such as a seat on a bench or a place at a workstation. Behavior names what an agent does there; the game or a behavior-tree action interprets it. Agent is the ID of the agent holding the slot, empty when the slot is free.
type SmartSlot struct {
	ID       string
	X, Y     float64
	Tags     []string
	Behavior string
	Agent    string
}

// SmartObject is a world object that advertises interaction slots. Only enabled objects are found by queries and can be claimed.
type SmartObject struct {
	ID      string
	X, Y    float64
	Enabled bool
	Slots   []SmartSlot
}

// SmartQuery filters slots: a slot matches when it carries every tag in Tags.
type SmartQuery struct{ Tags []string }

// SmartClaim names a slot on an object and, once granted, the agent holding it.
type SmartClaim struct{ ObjectID, SlotID, Agent string }

// SmartSnapshot is the full registry state, objects sorted by ID and slots by ID, for saves and rollback.
type SmartSnapshot struct{ Objects []SmartObject }

// SmartObjects is a deterministic registry of smart objects and their slot claims. It is not safe for concurrent use.
type SmartObjects struct {
	objects    map[string]SmartObject
	onReleased func(SmartClaim)
}

// NewSmartObjects returns an empty registry.
func NewSmartObjects() *SmartObjects { return &SmartObjects{objects: map[string]SmartObject{}} }

// SetOnReleased sets the callback run after a claim is released, whether by Release or by Disable.
func (s *SmartObjects) SetOnReleased(fn func(SmartClaim)) {
	if s != nil {
		s.onReleased = fn
	}
}

// Register adds or replaces an object, enabled. The registry keeps its own copy of the slots, sorted by ID, so later changes to o do not reach it. An object with an empty ID is ignored.
func (s *SmartObjects) Register(o SmartObject) {
	if s == nil || o.ID == "" {
		return
	}
	o = cloneSmartObject(o)
	o.Enabled = true
	sort.SliceStable(o.Slots, func(i, j int) bool { return o.Slots[i].ID < o.Slots[j].ID })
	s.objects[o.ID] = o
}

// FindInRadius returns the free slots matching q on enabled objects within r of (x, y), ordered by object ID then slot ID. The returned claims have no Agent; pass their IDs to Claim.
func (s *SmartObjects) FindInRadius(x, y, r float64, q SmartQuery) []SmartClaim {
	if s == nil || r < 0 {
		return nil
	}
	var out []SmartClaim
	for _, o := range s.objects {
		if !o.Enabled || (o.X-x)*(o.X-x)+(o.Y-y)*(o.Y-y) > r*r {
			continue
		}
		for _, sl := range o.Slots {
			if sl.Agent == "" && tagsMatch(sl.Tags, q.Tags) {
				out = append(out, SmartClaim{ObjectID: o.ID, SlotID: sl.ID})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ObjectID != out[j].ObjectID {
			return out[i].ObjectID < out[j].ObjectID
		}
		return out[i].SlotID < out[j].SlotID
	})
	return out
}

func tagsMatch(have, need []string) bool {
	for _, n := range need {
		if !slices.Contains(have, n) {
			return false
		}
	}
	return true
}

// Claim gives slot on object obj to agent. It fails when the agent ID is empty, the object is unknown or disabled, the slot does not exist, or another claim holds it.
func (s *SmartObjects) Claim(agent, obj, slot string) (SmartClaim, bool) {
	if s == nil || agent == "" {
		return SmartClaim{}, false
	}
	o, ok := s.objects[obj]
	if !ok || !o.Enabled {
		return SmartClaim{}, false
	}
	for i := range o.Slots {
		if o.Slots[i].ID == slot {
			if o.Slots[i].Agent != "" {
				return SmartClaim{}, false
			}
			o.Slots[i].Agent = agent
			return SmartClaim{obj, slot, agent}, true
		}
	}
	return SmartClaim{}, false
}

// Use reports whether c is still held: the object is enabled and the slot belongs to c.Agent. A behavior calls it each step to learn whether the claim was lost.
func (s *SmartObjects) Use(c SmartClaim) bool {
	if s == nil || c.Agent == "" {
		return false
	}
	o, ok := s.objects[c.ObjectID]
	if !ok || !o.Enabled {
		return false
	}
	for _, sl := range o.Slots {
		if sl.ID == c.SlotID {
			return sl.Agent == c.Agent
		}
	}
	return false
}

// Release frees the slot c holds and runs the release callback. It reports false, and does nothing, when c does not hold the slot.
func (s *SmartObjects) Release(c SmartClaim) bool {
	if s == nil || c.Agent == "" {
		return false
	}
	o, ok := s.objects[c.ObjectID]
	if !ok {
		return false
	}
	for i := range o.Slots {
		if o.Slots[i].ID == c.SlotID && o.Slots[i].Agent == c.Agent {
			o.Slots[i].Agent = ""
			if s.onReleased != nil {
				s.onReleased(c)
			}
			return true
		}
	}
	return false
}

// Disable hides an object from queries and claims and releases every claim on it, running the release callback once per claim in slot order after the object is disabled.
func (s *SmartObjects) Disable(id string) {
	if s == nil {
		return
	}
	o, ok := s.objects[id]
	if !ok {
		return
	}
	o.Enabled = false
	var released []SmartClaim
	for i := range o.Slots {
		if o.Slots[i].Agent != "" {
			released = append(released, SmartClaim{id, o.Slots[i].ID, o.Slots[i].Agent})
			o.Slots[i].Agent = ""
		}
	}
	s.objects[id] = o
	if s.onReleased != nil {
		for _, c := range released {
			s.onReleased(c)
		}
	}
}

// Enable makes a disabled object visible to queries and claims again. Its slots are all free.
func (s *SmartObjects) Enable(id string) {
	if s == nil {
		return
	}
	if o, ok := s.objects[id]; ok {
		o.Enabled = true
		s.objects[id] = o
	}
}

// Snapshot returns a deep copy of the registry, objects sorted by ID.
func (s *SmartObjects) Snapshot() SmartSnapshot {
	if s == nil {
		return SmartSnapshot{}
	}
	out := SmartSnapshot{Objects: make([]SmartObject, 0, len(s.objects))}
	for _, o := range s.objects {
		out.Objects = append(out.Objects, cloneSmartObject(o))
	}
	sort.Slice(out.Objects, func(i, j int) bool { return out.Objects[i].ID < out.Objects[j].ID })
	return out
}

// Restore replaces the registry with a deep copy of snap. It does not run the release callback.
func (s *SmartObjects) Restore(snap SmartSnapshot) {
	if s == nil {
		return
	}
	s.objects = make(map[string]SmartObject, len(snap.Objects))
	for _, o := range snap.Objects {
		if o.ID != "" {
			s.objects[o.ID] = cloneSmartObject(o)
		}
	}
}

func cloneSmartObject(o SmartObject) SmartObject {
	slots := make([]SmartSlot, len(o.Slots))
	copy(slots, o.Slots)
	for i := range slots {
		slots[i].Tags = slices.Clone(slots[i].Tags)
	}
	o.Slots = slots
	return o
}
