package entities

type cmdKind uint8

const (
	cmdSpawn cmdKind = iota + 1
	cmdDestroy
	cmdSet
	cmdRemove
	cmdDefer
)

type cmdEntry struct {
	kind   cmdKind
	entity Entity
	prefab *Prefab
	fn     func(w *World)
	op     anyCmdQueue
	index  int
}

type anyCmdQueue interface {
	applySet(w *World, e Entity, idx int)
	applyRemove(w *World, e Entity)
	resetLen()
	release()
}

type typedCmdQueue[T any] struct {
	values []T
}

func (q *typedCmdQueue[T]) applySet(w *World, e Entity, idx int) {
	Set(w, e, q.values[idx])
}

func (q *typedCmdQueue[T]) applyRemove(w *World, e Entity) {
	Remove[T](w, e)
}

func (q *typedCmdQueue[T]) resetLen() {
	if len(q.values) > 0 {
		clear(q.values)
		q.values = q.values[:0]
	}
}

func (q *typedCmdQueue[T]) release() {
	q.values = nil
}

// Commands records deferred structural changes against a World so systems and query callbacks can spawn, destroy, and add or remove components without mutating stores during iteration.
//
// Commands are applied in exact record order by World.ApplyCommands (and automatically at the end of Scheduler.Step, or immediately after a system configured with FlushAfter). Backing buffers are reused across flushes so steady-state recording and applying perform zero heap allocations.
type Commands struct {
	world        *World
	entries      []cmdEntry
	head         int
	applying     bool
	queues       []anyCmdQueue
	queuesByType map[typeKey]anyCmdQueue
}

// Commands returns the deferred command buffer belonging to w.
// It returns nil if w is nil.
func (w *World) Commands() *Commands {
	if w == nil {
		return nil
	}
	if w.commands.world == nil {
		if w.forbidParallelMutation("World.Commands") {
			return nil
		}
		w.commands.world = w
	}
	return &w.commands
}

func ensureCmdQueue[T any](c *Commands) *typedCmdQueue[T] {
	k := typeKeyOf[T]()
	if c.queuesByType != nil {
		if q, ok := c.queuesByType[k]; ok {
			return q.(*typedCmdQueue[T])
		}
	} else {
		c.queuesByType = make(map[typeKey]anyCmdQueue)
	}
	q := &typedCmdQueue[T]{}
	c.queuesByType[k] = q
	c.queues = append(c.queues, q)
	return q
}

// Spawn reserves an entity handle immediately and records a deferred spawn.
//
// The returned Entity is not alive until ApplyCommands runs (World.Alive returns false and World.Count, World.Each and World.Snapshot exclude it), but it may be passed to SetLater, RemoveLater and Destroy or stored in components right away. If p is non-nil, p's component builders apply when the spawn runs. It returns Zero if c is nil or its World is disposed.
func (c *Commands) Spawn(p *Prefab) Entity {
	if c == nil || c.world == nil || c.world.forbidParallelMutation("Commands.Spawn") || c.world.disposed {
		return Zero
	}
	e := c.world.reserve()
	if e == Zero {
		return Zero
	}
	c.entries = append(c.entries, cmdEntry{
		kind:   cmdSpawn,
		entity: e,
		prefab: p,
	})
	return e
}

// Destroy records a deferred World.Destroy for e.
// Destroying an already-dead entity or destroying the same entity more than once is a safe no-op when applied.
func (c *Commands) Destroy(e Entity) {
	if c == nil || c.world == nil || c.world.forbidParallelMutation("Commands.Destroy") || c.world.disposed || e == Zero {
		return
	}
	c.entries = append(c.entries, cmdEntry{
		kind:   cmdDestroy,
		entity: e,
	})
}

// Defer records fn to run against the World in record order when ApplyCommands runs.
func (c *Commands) Defer(fn func(w *World)) {
	if c == nil || c.world == nil || c.world.forbidParallelMutation("Commands.Defer") || c.world.disposed || fn == nil {
		return
	}
	c.entries = append(c.entries, cmdEntry{
		kind: cmdDefer,
		fn:   fn,
	})
}

// SetLater records a deferred Set[T] for entity e.
// It accepts both live entities and reserved handles returned by Commands.Spawn.
func SetLater[T any](c *Commands, e Entity, v T) {
	if c == nil || c.world == nil || c.world.forbidParallelMutation("SetLater") || c.world.disposed || e == Zero {
		return
	}
	q := ensureCmdQueue[T](c)
	idx := len(q.values)
	q.values = append(q.values, v)
	c.entries = append(c.entries, cmdEntry{
		kind:   cmdSet,
		entity: e,
		op:     q,
		index:  idx,
	})
}

// RemoveLater records a deferred Remove[T] for entity e.
func RemoveLater[T any](c *Commands, e Entity) {
	if c == nil || c.world == nil || c.world.forbidParallelMutation("RemoveLater") || c.world.disposed || e == Zero {
		return
	}
	q := ensureCmdQueue[T](c)
	c.entries = append(c.entries, cmdEntry{
		kind:   cmdRemove,
		entity: e,
		op:     q,
	})
}

// ApplyCommands executes all recorded commands on w in record order and returns how many ran.
//
// Commands recorded while ApplyCommands is running (from Defer callbacks or lifecycle hooks) are appended to the queue and executed in FIFO order before ApplyCommands returns. Calling ApplyCommands re-entrantly while it is already running returns 0; the outer call drains the remaining queue.
func (w *World) ApplyCommands() int {
	if w == nil || w.forbidParallelMutation("World.ApplyCommands") || w.disposed {
		return 0
	}
	c := &w.commands
	if c.applying || len(c.entries) == 0 {
		return 0
	}
	c.applying = true
	defer func() {
		for i := c.head; i < len(c.entries); i++ {
			if c.entries[i].kind == cmdSpawn {
				w.releaseReserved(c.entries[i].entity)
			}
		}
		c.applying = false
		c.clear()
	}()

	ran := 0
	for c.head < len(c.entries) {
		if w.disposed {
			break
		}
		entry := c.entries[c.head]
		c.entries[c.head] = cmdEntry{}
		c.head++
		ran++
		switch entry.kind {
		case cmdSpawn:
			w.applySpawn(entry.entity, entry.prefab)
		case cmdDestroy:
			w.Destroy(entry.entity)
		case cmdSet:
			entry.op.applySet(w, entry.entity, entry.index)
		case cmdRemove:
			entry.op.applyRemove(w, entry.entity)
		case cmdDefer:
			if entry.fn != nil {
				entry.fn(w)
			}
		}
	}
	return ran
}

func (c *Commands) clear() {
	if len(c.entries) > 0 {
		clear(c.entries)
		c.entries = c.entries[:0]
	}
	c.head = 0
	for _, q := range c.queues {
		q.resetLen()
	}
}

func (c *Commands) reset() {
	c.entries = nil
	c.head = 0
	for _, q := range c.queues {
		q.release()
	}
}
