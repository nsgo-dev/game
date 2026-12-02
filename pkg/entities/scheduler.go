package entities

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrEmptySystemName reports a system or ordering constraint with an empty name.
	ErrEmptySystemName = errors.New("entities: empty system name")
	// ErrDuplicateSystem reports registering a system whose name is already present in the Scheduler.
	ErrDuplicateSystem = errors.New("entities: duplicate system name")
	// ErrNilSystem reports registering a system with a nil update function.
	ErrNilSystem = errors.New("entities: nil system function")
	// ErrUnknownSystem reports a Before/After constraint or SetEnabled call naming a system that was never registered.
	ErrUnknownSystem = errors.New("entities: unknown system dependency")
	// ErrSystemCycle reports a cycle in the system ordering constraints.
	ErrSystemCycle = errors.New("entities: cyclic system dependency")
	// ErrInvalidProcessMode reports registering a system with an unrecognized ProcessMode value.
	ErrInvalidProcessMode = errors.New("entities: invalid process mode")
)

// ProcessMode controls whether a system runs during Scheduler.Step, Scheduler.StepPaused, or both.
type ProcessMode uint8

const (
	// ProcessPausable runs the system during Scheduler.Step only (the default).
	ProcessPausable ProcessMode = iota
	// ProcessWhenPaused runs the system during Scheduler.StepPaused only.
	ProcessWhenPaused
	// ProcessAlways runs the system during both Scheduler.Step and Scheduler.StepPaused.
	ProcessAlways
)

// String returns the human-readable name of m.
func (m ProcessMode) String() string {
	switch m {
	case ProcessPausable:
		return "pausable"
	case ProcessWhenPaused:
		return "when_paused"
	case ProcessAlways:
		return "always"
	default:
		return fmt.Sprintf("ProcessMode(%d)", m)
	}
}

// SystemOption configures ordering constraints, conditions, flushing, or process mode on a system added to a Scheduler.
type SystemOption func(*systemEntry)

// WorldCondition decides whether a system runs for the current world.
type WorldCondition func(*World) bool

// Before constrains the system to run before the system named other.
func Before(other string) SystemOption {
	return func(s *systemEntry) {
		s.before = append(s.before, other)
	}
}

// After constrains the system to run after the system named other.
func After(other string) SystemOption {
	return func(s *systemEntry) {
		s.after = append(s.after, other)
	}
}

// RunIf runs the system only when cond is true for the current world. The condition is evaluated in Step immediately before the system, in resolved order; a nil condition always holds.
func RunIf(cond WorldCondition) SystemOption { return func(s *systemEntry) { s.cond = cond } }

// FlushAfter applies World.ApplyCommands immediately after this system runs in Scheduler.Step or Scheduler.StepPaused, so later systems in the same step see its deferred spawns, destroys and component changes.
// Without FlushAfter, Scheduler.Step and Scheduler.StepPaused apply pending commands once after the last system finishes.
func FlushAfter() SystemOption { return func(s *systemEntry) { s.flushAfter = true } }

// Mode sets the ProcessMode that decides whether the system runs in Scheduler.Step, Scheduler.StepPaused, or both.
func Mode(m ProcessMode) SystemOption { return func(s *systemEntry) { s.mode = m } }

// Slices runs a system every step but scopes its entity iteration to a deterministic 1/k of the entities that match it: on each Step or StepPaused call the scheduler advances one slice, and World.Slice reports that slice and the dt summed over its k steps. Each1Slice, Each2Slice and Each3Slice visit only the entities whose stable SliceOf handle belongs to the current slice, passing that summed dt to the callback, so an entity is visited once per k steps and its accumulated dt is neither lost nor doubled. The slice of an entity is a stable hash of its generational handle, never iteration order or a random draw, so despawns do not reshuffle the other entities, replays match, and a wave spawned on one step spreads across k steps instead of spiking every k-th step. k <= 1 runs every step without slicing. Slices does not gate the system as a whole; use RunIf for that.
func Slices(k int) SystemOption {
	return func(s *systemEntry) {
		if k > 1 {
			s.slices = k
			return
		}
		s.slices = 0
	}
}

// Not negates a world condition. A nil condition always holds, as it does for RunIf, so Not(nil) never holds.
func Not(cond WorldCondition) WorldCondition {
	return func(w *World) bool { return cond != nil && !cond(w) }
}

// And returns a condition that holds when every non-nil condition holds, evaluated in order and stopping at the first that does not. With no non-nil conditions it always holds.
func And(conds ...WorldCondition) WorldCondition {
	return func(w *World) bool {
		for _, cond := range conds {
			if cond != nil && !cond(w) {
				return false
			}
		}
		return true
	}
}

// Or returns a condition that holds when any non-nil condition holds, evaluated in order and stopping at the first that does. With no non-nil conditions it never holds.
func Or(conds ...WorldCondition) WorldCondition {
	return func(w *World) bool {
		for _, cond := range conds {
			if cond != nil && cond(w) {
				return true
			}
		}
		return false
	}
}

type systemEntry struct {
	name       string
	fn         func(w *World, dt time.Duration)
	before     []string
	after      []string
	cond       WorldCondition
	flushAfter bool
	mode       ProcessMode
	disabled   bool
	slices     int
	// sliceTotal is the dt summed over every step since the system was registered, and sliceRuns records sliceTotal when each slice last ran, so a slice's Delta is the dt accumulated since its previous turn even across disabled steps.
	sliceTotal time.Duration
	sliceRuns  []time.Duration
}

func (e *systemEntry) runsIn(paused bool) bool {
	if paused {
		return e.mode == ProcessWhenPaused || e.mode == ProcessAlways
	}
	return e.mode == ProcessPausable || e.mode == ProcessAlways
}

// Scheduler runs named systems over a World in a deterministic topological order derived from Before and After constraints.
//
// Ties between unconstrained systems are broken by registration order. The zero value of Scheduler is ready to use.
type Scheduler struct {
	systems []systemEntry
	byName  map[string]int
	order   []int
	dirty   bool
	// steps counts Step and StepPaused calls and sets the phase of Slices systems.
	steps uint64
}

// NewScheduler returns an empty Scheduler.
func NewScheduler() *Scheduler {
	return &Scheduler{}
}

// HasSystem reports whether a system named name has been registered on s.
func (s *Scheduler) HasSystem(name string) bool {
	if s == nil || name == "" {
		return false
	}
	_, exists := s.byName[name]
	return exists
}

// SetEnabled switches the named system on or off without altering its place in the resolved execution order.
// Calling SetEnabled during Step or StepPaused takes effect immediately for systems that have not yet run in the current step.
func (s *Scheduler) SetEnabled(name string, enabled bool) error {
	if name == "" {
		return ErrEmptySystemName
	}
	if s == nil {
		return fmt.Errorf("entities: system %q: %w", name, ErrUnknownSystem)
	}
	idx, ok := s.byName[name]
	if !ok {
		return fmt.Errorf("entities: system %q: %w", name, ErrUnknownSystem)
	}
	s.systems[idx].disabled = !enabled
	return nil
}

// Enabled reports whether a system named name is registered on s and currently enabled.
func (s *Scheduler) Enabled(name string) bool {
	if s == nil || name == "" {
		return false
	}
	idx, ok := s.byName[name]
	if !ok {
		return false
	}
	return !s.systems[idx].disabled
}

// AddSystem registers a named system with optional Before/After constraints.
//
// Constraint targets may be registered later; missing targets and dependency cycles are reported by Build and Step. Immediate errors (empty name, duplicate name, nil function, empty target, or self-dependency) are returned right away without modifying s.
func (s *Scheduler) AddSystem(name string, fn func(w *World, dt time.Duration), opts ...SystemOption) error {
	if name == "" {
		return ErrEmptySystemName
	}
	if fn == nil {
		return fmt.Errorf("entities: system %q: %w", name, ErrNilSystem)
	}
	if _, exists := s.byName[name]; exists {
		return fmt.Errorf("entities: system %q: %w", name, ErrDuplicateSystem)
	}
	entry := systemEntry{name: name, fn: fn}
	for _, opt := range opts {
		if opt != nil {
			opt(&entry)
		}
	}
	if entry.mode > ProcessAlways {
		return fmt.Errorf("entities: system %q: %w (%d)", name, ErrInvalidProcessMode, entry.mode)
	}
	for _, target := range entry.before {
		if target == "" {
			return fmt.Errorf("entities: system %q Before: %w", name, ErrEmptySystemName)
		}
		if target == name {
			return fmt.Errorf("entities: system %q cannot run before itself: %w", name, ErrSystemCycle)
		}
	}
	for _, target := range entry.after {
		if target == "" {
			return fmt.Errorf("entities: system %q After: %w", name, ErrEmptySystemName)
		}
		if target == name {
			return fmt.Errorf("entities: system %q cannot run after itself: %w", name, ErrSystemCycle)
		}
	}
	if entry.slices > 1 {
		entry.sliceRuns = make([]time.Duration, entry.slices)
	}
	if s.byName == nil {
		s.byName = make(map[string]int)
	}
	s.byName[name] = len(s.systems)
	s.systems = append(s.systems, entry)
	s.dirty = true
	return nil
}

// Build validates all Before/After constraints and resolves the deterministic execution order using Kahn's algorithm with registration-order tie-breaking.
func (s *Scheduler) Build() error {
	n := len(s.systems)
	if n == 0 {
		s.order = s.order[:0]
		s.dirty = false
		return nil
	}

	adj := make([][]int, n)
	inDegree := make([]int, n)
	seenEdge := make(map[uint64]struct{})
	addEdge := func(from, to int) {
		key := uint64(from)<<32 | uint64(to)
		if _, dup := seenEdge[key]; dup {
			return
		}
		seenEdge[key] = struct{}{}
		adj[from] = append(adj[from], to)
		inDegree[to]++
	}

	for i, sys := range s.systems {
		for _, target := range sys.before {
			to, ok := s.byName[target]
			if !ok {
				return fmt.Errorf("entities: system %q Before %q: %w", sys.name, target, ErrUnknownSystem)
			}
			addEdge(i, to)
		}
		for _, target := range sys.after {
			from, ok := s.byName[target]
			if !ok {
				return fmt.Errorf("entities: system %q After %q: %w", sys.name, target, ErrUnknownSystem)
			}
			addEdge(from, i)
		}
	}

	var ready intMinHeap
	for i := 0; i < n; i++ {
		if inDegree[i] == 0 {
			ready.push(i)
		}
	}

	order := make([]int, 0, n)
	for len(ready) > 0 {
		u := ready.pop()
		order = append(order, u)
		for _, v := range adj[u] {
			inDegree[v]--
			if inDegree[v] == 0 {
				ready.push(v)
			}
		}
	}

	if len(order) != n {
		var stuck []string
		for i := 0; i < n; i++ {
			if inDegree[i] > 0 {
				stuck = append(stuck, s.systems[i].name)
			}
		}
		return fmt.Errorf("entities: systems [%s]: %w", strings.Join(stuck, ", "), ErrSystemCycle)
	}

	s.order = order
	s.dirty = false
	return nil
}

// Order returns the resolved system names in execution order.
// It resolves the schedule lazily if needed and returns nil if the schedule is empty or invalid.
func (s *Scheduler) Order() []string {
	if s.dirty {
		if err := s.Build(); err != nil {
			return nil
		}
	}
	if len(s.order) == 0 {
		return nil
	}
	out := make([]string, len(s.order))
	for i, idx := range s.order {
		out[i] = s.systems[idx].name
	}
	return out
}

// String formats the resolved system order as "a -> b -> c" for debug overlays and logs.
func (s *Scheduler) String() string {
	return strings.Join(s.Order(), " -> ")
}

// Step resolves the schedule if needed and runs every enabled ProcessPausable and ProcessAlways system on w with dt in exact resolved order.
// Systems configured with FlushAfter apply w's deferred commands immediately after running; Step also calls w.ApplyCommands at the end of the step.
// Once built, Step performs zero heap allocations of its own.
func (s *Scheduler) Step(w *World, dt time.Duration) error {
	return s.step(w, dt, false)
}

// StepPaused resolves the schedule if needed and runs every enabled ProcessWhenPaused and ProcessAlways system on w with dt in exact resolved order.
// Systems configured with FlushAfter apply w's deferred commands immediately after running; StepPaused also calls w.ApplyCommands at the end of the step.
// Once built, StepPaused performs zero heap allocations of its own.
func (s *Scheduler) StepPaused(w *World, dt time.Duration) error {
	return s.step(w, dt, true)
}

func (s *Scheduler) step(w *World, dt time.Duration, paused bool) error {
	if s.dirty {
		if err := s.Build(); err != nil {
			return err
		}
	}
	// The phase advances once per Step or StepPaused call. Sliced systems accumulate dt for the calls in which they can run, even while disabled, so re-enabling a system loses no time for the entities it visits and a paused-only system does not count active frames.
	s.steps++
	for _, idx := range s.order {
		sys := &s.systems[idx]
		if sys.slices > 1 && sys.runsIn(paused) {
			sys.sliceTotal += dt
		}
		if sys.disabled || !sys.runsIn(paused) {
			continue
		}
		if w != nil {
			// Each system run starts a new change tick, so a tick saved by one system orders every change made by later systems after it.
			w.changeTick++
			if sys.slices > 1 {
				index := int((s.steps - 1) % uint64(sys.slices))
				w.slice = Slice{Index: index, Count: sys.slices, Delta: sys.sliceTotal - sys.sliceRuns[index]}
			} else {
				w.slice = Slice{Count: 1, Delta: dt}
			}
		}
		if sys.cond == nil || sys.cond(w) {
			sys.fn(w, dt)
			if sys.slices > 1 && w != nil {
				// Consume the window only for a run that happened, so a skipped RunIf or a disabled step keeps accumulating for the slice's next real visit.
				index := int((s.steps - 1) % uint64(sys.slices))
				sys.sliceRuns[index] = sys.sliceTotal
			}
			if sys.flushAfter && w != nil {
				w.ApplyCommands()
			}
		}
	}
	if w != nil {
		w.slice = Slice{}
		w.ApplyCommands()
	}
	return nil
}

// intMinHeap is a minimal binary min-heap of registration indices for deterministic Kahn tie-breaking.
type intMinHeap []int

func (h *intMinHeap) push(v int) {
	*h = append(*h, v)
	i := len(*h) - 1
	for i > 0 {
		p := (i - 1) / 2
		if (*h)[p] <= (*h)[i] {
			break
		}
		(*h)[p], (*h)[i] = (*h)[i], (*h)[p]
		i = p
	}
}

func (h *intMinHeap) pop() int {
	s := *h
	minVal := s[0]
	last := len(s) - 1
	s[0] = s[last]
	s = s[:last]
	*h = s
	i := 0
	for {
		l := 2*i + 1
		if l >= len(s) {
			break
		}
		smallest := l
		if r := l + 1; r < len(s) && s[r] < s[l] {
			smallest = r
		}
		if s[i] <= s[smallest] {
			break
		}
		s[i], s[smallest] = s[smallest], s[i]
		i = smallest
	}
	return minVal
}
