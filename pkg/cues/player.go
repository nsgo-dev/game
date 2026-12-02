package cues

import (
	"cmp"
	"slices"
)

// EventKind identifies a cue lifecycle event.
type EventKind uint8

const (
	// EventExecuted fires a one-shot cue, one whose Once is set.
	EventExecuted EventKind = iota + 1
	// EventAdded starts a while-active cue, one whose WhileActive is set, on a target.
	EventAdded
	// EventRemoved stops a while-active cue on a target.
	EventRemoved
)

// Event is a deterministic cue notification. Target identifies the cue's owner, and Instance distinguishes repeated executions of the same tag on one target in one step.
type Event struct {
	Tag, Target, Instance string
	Kind                  EventKind
	Step                  uint64
}

// Active identifies a while-active cue present in a gameplay state.
type Active struct{ Tag, Target string }

// Hooks connects cue data to client presentation. Nil hooks are skipped.
type Hooks struct {
	Particles func(Particles, Event)
	Sound     func(Sound, Event)
	Shake     func(Shake, Event)
	Flash     func(Flash, Event)
	Animation func(string, Event)
	// Stop is called once when an active cue is removed, and receives the removal event.
	Stop func(Cue, Event)
}

type activeKey struct{ tag, target string }

type onceKey struct {
	tag, target, instance string
	step                  uint64
}

// Player dispatches cues on a client. It has no graphics or audio dependency, so a headless server can keep cue data loaded without constructing one.
type Player struct {
	hooks  Hooks
	byTag  map[string]Cue
	active map[activeKey]struct{}
	fired  map[onceKey]struct{}
}

// NewPlayer returns a player for set. Hooks may be zero-valued.
func NewPlayer(set *Set, hooks Hooks) (*Player, error) {
	if err := Validate(set); err != nil {
		return nil, err
	}
	p := &Player{hooks: hooks, byTag: make(map[string]Cue, len(set.Cues)), active: make(map[activeKey]struct{}), fired: make(map[onceKey]struct{})}
	for _, c := range set.Cues {
		p.byTag[c.Tag] = c
	}
	return p, nil
}

// Dispatch delivers one event. An EventExecuted starts a Once cue's handlers unless the same tag, target, instance and step already fired, as when rollback re-simulation replays it. An EventAdded starts a WhileActive cue's handlers unless the cue is already active on the target, and an EventRemoved stops an active cue. Events for unknown tags, and events a cue does not react to, are ignored.
func (p *Player) Dispatch(e Event) {
	c, ok := p.byTag[e.Tag]
	if !ok {
		return
	}
	key := activeKey{e.Tag, e.Target}
	switch e.Kind {
	case EventExecuted:
		if !c.Once {
			return
		}
		k := onceKey{e.Tag, e.Target, e.Instance, e.Step}
		if _, ok := p.fired[k]; ok {
			return
		}
		p.fired[k] = struct{}{}
		p.start(c, e)
	case EventAdded:
		if !c.WhileActive {
			return
		}
		if _, ok := p.active[key]; ok {
			return
		}
		p.active[key] = struct{}{}
		p.start(c, e)
	case EventRemoved:
		if _, ok := p.active[key]; !ok {
			return
		}
		delete(p.active, key)
		if p.hooks.Stop != nil {
			p.hooks.Stop(c, e)
		}
	}
}

func (p *Player) start(c Cue, e Event) {
	if c.Particles != nil && p.hooks.Particles != nil {
		p.hooks.Particles(*c.Particles, e)
	}
	if c.Sound != nil && p.hooks.Sound != nil {
		p.hooks.Sound(*c.Sound, e)
	}
	if c.Shake != nil && p.hooks.Shake != nil {
		p.hooks.Shake(*c.Shake, e)
	}
	if c.Flash != nil && p.hooks.Flash != nil {
		p.hooks.Flash(*c.Flash, e)
	}
	if c.Animation != "" && p.hooks.Animation != nil {
		p.hooks.Animation(c.Animation, e)
	}
}

// sortedActive returns the active cues ordered by tag, then target.
func (p *Player) sortedActive() []activeKey {
	keys := make([]activeKey, 0, len(p.active))
	for k := range p.active {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b activeKey) int {
		return cmp.Or(cmp.Compare(a.tag, b.tag), cmp.Compare(a.target, b.target))
	})
	return keys
}

// Reconcile makes the active while-active cues match states, the cues active in the gameplay state at step. Call it after a rollback, once re-simulation has reached the present step, with that step's state: cues missing from states stop first, ordered by tag and then target, and newly present cues start in input order, so a cue active both before and after the rollback keeps playing without a restart.
func (p *Player) Reconcile(states []Active, step uint64) {
	want := make(map[activeKey]struct{}, len(states))
	for _, s := range states {
		want[activeKey{s.Tag, s.Target}] = struct{}{}
	}
	for _, k := range p.sortedActive() {
		if _, ok := want[k]; !ok {
			p.Dispatch(Event{Tag: k.tag, Target: k.target, Kind: EventRemoved, Step: step})
		}
	}
	for _, s := range states {
		p.Dispatch(Event{Tag: s.Tag, Target: s.Target, Kind: EventAdded, Step: step})
	}
}

// Forget drops the one-shot records of steps before step. Call it with the oldest step a rollback can still return to, such as the last confirmed step, so the records do not grow for the whole session; a one-shot replayed from a forgotten step would fire again.
func (p *Player) Forget(before uint64) {
	for k := range p.fired {
		if k.step < before {
			delete(p.fired, k)
		}
	}
}

// DispatchAll delivers each event in events in order.
func (p *Player) DispatchAll(events []Event) {
	if p == nil {
		return
	}
	for _, e := range events {
		p.Dispatch(e)
	}
}

// IsActive reports whether the while-active cue tag is currently active on target.
func (p *Player) IsActive(tag, target string) bool {
	if p == nil {
		return false
	}
	_, ok := p.active[activeKey{tag: tag, target: target}]
	return ok
}

// Active returns the currently active while-active cues ordered by tag and then target.
func (p *Player) Active() []Active {
	if p == nil {
		return nil
	}
	keys := p.sortedActive()
	if len(keys) == 0 {
		return nil
	}
	out := make([]Active, len(keys))
	for i, k := range keys {
		out[i] = Active{Tag: k.tag, Target: k.target}
	}
	return out
}

// Reset stops every active cue, ordered by tag and then target, and clears the one-shot records.
func (p *Player) Reset(step uint64) {
	for _, k := range p.sortedActive() {
		p.Dispatch(Event{Tag: k.tag, Target: k.target, Kind: EventRemoved, Step: step})
	}
	clear(p.fired)
}
