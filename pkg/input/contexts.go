package input

import (
	"cmp"
	"maps"
	"slices"
)

// InputContext is a named set of action bindings for one mode of play, such as walking, driving or a menu, pushed onto an Actions with PushContext.
//
// While a context is enabled its bindings are evaluated together with the bindings made with Bind. A physical Input bound in a context consumes that Input for every context of lower precedence and for the bindings made with Bind, so they do not see it: a menu context that binds Enter to "confirm" stops a gameplay binding of Enter to "interact" from firing until the menu is popped or disabled.
type InputContext struct {
	// Name identifies the context; pushing a context with the name of one already pushed replaces it.
	Name string
	// Priority orders contexts: a higher priority takes precedence, and among equal priorities the context pushed last does.
	Priority int
	// Bindings maps action names to the physical inputs that drive them while the context is enabled.
	Bindings map[string][]Input
	// ActionBindings maps action names to bindings with optional fixed-step triggers and value modifiers while the context is enabled.
	// When an action appears in both Bindings and ActionBindings, Bindings entries are evaluated first followed by ActionBindings entries.
	ActionBindings map[string][]ActionBinding
}

type pushedContext struct {
	name           string
	priority       int
	seq            uint64
	enabled        bool
	bindings       map[string][]Input
	actionBindings map[string][]ActionBinding
	unboundActions map[string]bool
}

func buildContextLayer(plain map[string][]Input, rich map[string][]ActionBinding) (map[string][]Input, map[string][]ActionBinding) {
	names := make(map[string]struct{}, len(plain)+len(rich))
	for name, inputs := range plain {
		if name != "" && len(inputs) > 0 {
			names[name] = struct{}{}
		}
	}
	for name, list := range rich {
		if name != "" && len(list) > 0 {
			names[name] = struct{}{}
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	outPlain := make(map[string][]Input, len(names))
	var outRich map[string][]ActionBinding
	for name := range names {
		p := plain[name]
		r := rich[name]
		inputs := make([]Input, 0, len(p)+len(r))
		var combined []ActionBinding
		hasMeta := actionBindingHasMeta(r)
		if hasMeta {
			combined = make([]ActionBinding, 0, len(p)+len(r))
		}
		for _, in := range p {
			n := normalizeInput(in)
			inputs = append(inputs, n)
			if hasMeta {
				combined = append(combined, ActionBinding{Input: n})
			}
		}
		for _, ab := range r {
			cp := cloneActionBinding(ab)
			inputs = append(inputs, cp.Input)
			if hasMeta {
				combined = append(combined, cp)
			}
		}
		if len(inputs) > 0 {
			outPlain[name] = inputs
		}
		if hasMeta && len(combined) > 0 {
			if outRich == nil {
				outRich = make(map[string][]ActionBinding)
			}
			outRich[name] = combined
		}
	}
	return outPlain, outRich
}

// PushContext adds c to a, enabled, replacing any context already pushed under c.Name. A context with an empty name is ignored. a keeps its own copy of c.Bindings and c.ActionBindings.
func (a *Actions) PushContext(c InputContext) {
	if a == nil || c.Name == "" {
		return
	}
	bindings, actionBindings := buildContextLayer(c.Bindings, c.ActionBindings)
	before := a.liveBindings()
	a.ctxSeq++
	pc := pushedContext{
		name:           c.Name,
		priority:       c.Priority,
		seq:            a.ctxSeq,
		enabled:        true,
		bindings:       bindings,
		actionBindings: actionBindings,
	}
	a.contexts = slices.DeleteFunc(a.contexts, func(p pushedContext) bool { return p.name == c.Name })
	a.contexts = append(a.contexts, pc)
	a.sortContexts()
	a.contextsChanged(before)
}

func (a *Actions) sortContexts() {
	// Highest priority first; among equal priorities the latest push first.
	slices.SortStableFunc(a.contexts, func(x, y pushedContext) int {
		if x.priority != y.priority {
			return cmp.Compare(y.priority, x.priority)
		}
		return cmp.Compare(y.seq, x.seq)
	})
}

// PopContext removes the context pushed under name and reports whether there was one.
func (a *Actions) PopContext(name string) bool {
	if a == nil {
		return false
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == name })
	if i < 0 {
		return false
	}
	before := a.liveBindings()
	a.contexts = slices.Delete(a.contexts, i, i+1)
	a.contextsChanged(before)
	return true
}

// SetContextEnabled enables or disables the context pushed under name, keeping its place among the other contexts, and reports whether there was one. A disabled context's bindings are neither evaluated nor consume input.
func (a *Actions) SetContextEnabled(name string, enabled bool) bool {
	if a == nil {
		return false
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == name })
	if i < 0 {
		return false
	}
	if a.contexts[i].enabled != enabled {
		before := a.liveBindings()
		a.contexts[i].enabled = enabled
		a.contextsChanged(before)
	}
	return true
}

// Contexts returns the names of the enabled contexts, highest precedence first.
func (a *Actions) Contexts() []string {
	if a == nil {
		return nil
	}
	var out []string
	for _, c := range a.contexts {
		if c.enabled {
			out = append(out, c.name)
		}
	}
	return out
}

// AllContexts returns the names of all pushed contexts (enabled and disabled), highest precedence first.
func (a *Actions) AllContexts() []string {
	if a == nil || len(a.contexts) == 0 {
		return nil
	}
	out := make([]string, len(a.contexts))
	for i, c := range a.contexts {
		out[i] = c.name
	}
	return out
}

// BindInContext replaces action's bindings inside the pushed context contextName with inputs, and reports whether contextName exists. Calling with no inputs unbinds action inside that context.
func (a *Actions) BindInContext(contextName, action string, inputs ...Input) bool {
	if a == nil || contextName == "" || action == "" {
		return false
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == contextName })
	if i < 0 {
		return false
	}
	if len(inputs) == 0 {
		return a.UnbindInContext(contextName, action)
	}
	before := a.liveBindings()
	c := &a.contexts[i]
	if c.bindings == nil {
		c.bindings = make(map[string][]Input)
	}
	list := make([]Input, len(inputs))
	for j, in := range inputs {
		list[j] = normalizeInput(in)
	}
	c.bindings[action] = list
	delete(c.actionBindings, action)
	delete(c.unboundActions, action)
	a.contextsChanged(before)
	return true
}

// BindActionInContext replaces action's bindings (with triggers and modifiers) inside the pushed context contextName, and reports whether contextName exists. Calling with no bindings unbinds action inside that context.
func (a *Actions) BindActionInContext(contextName, action string, bindings ...ActionBinding) bool {
	if a == nil || contextName == "" || action == "" {
		return false
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == contextName })
	if i < 0 {
		return false
	}
	if len(bindings) == 0 {
		return a.UnbindInContext(contextName, action)
	}
	before := a.liveBindings()
	c := &a.contexts[i]
	cloned := cloneActionBindings(bindings)
	inputs := make([]Input, len(cloned))
	for j, b := range cloned {
		inputs[j] = b.Input
	}
	if c.bindings == nil {
		c.bindings = make(map[string][]Input)
	}
	c.bindings[action] = inputs
	if actionBindingHasMeta(cloned) {
		if c.actionBindings == nil {
			c.actionBindings = make(map[string][]ActionBinding)
		}
		c.actionBindings[action] = cloned
	} else {
		delete(c.actionBindings, action)
	}
	delete(c.unboundActions, action)
	a.contextsChanged(before)
	return true
}

// UnbindInContext removes action from the pushed context contextName and records the unbinding so Save and Load keep action unbound in that context. It reports whether contextName exists.
func (a *Actions) UnbindInContext(contextName, action string) bool {
	if a == nil || contextName == "" || action == "" {
		return false
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == contextName })
	if i < 0 {
		return false
	}
	before := a.liveBindings()
	c := &a.contexts[i]
	delete(c.bindings, action)
	delete(c.actionBindings, action)
	if c.unboundActions == nil {
		c.unboundActions = make(map[string]bool)
	}
	c.unboundActions[action] = true
	a.contextsChanged(before)
	return true
}

// ContextBindings returns a copy of action's physical Inputs in the pushed context contextName, or nil if the context or action is absent.
func (a *Actions) ContextBindings(contextName, action string) []Input {
	if a == nil {
		return nil
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == contextName })
	if i < 0 {
		return nil
	}
	in := a.contexts[i].bindings[action]
	if len(in) == 0 {
		return nil
	}
	return slices.Clone(in)
}

// ContextActionBindings returns a deep copy of action's ActionBindings (including triggers and modifiers) in the pushed context contextName, or nil if the context or action is absent.
func (a *Actions) ContextActionBindings(contextName, action string) []ActionBinding {
	if a == nil {
		return nil
	}
	i := slices.IndexFunc(a.contexts, func(p pushedContext) bool { return p.name == contextName })
	if i < 0 {
		return nil
	}
	c := &a.contexts[i]
	if meta := c.actionBindings[action]; len(meta) > 0 {
		return cloneActionBindings(meta)
	}
	in := c.bindings[action]
	if len(in) == 0 {
		return nil
	}
	out := make([]ActionBinding, len(in))
	for j, v := range in {
		out[j] = ActionBinding{Input: v}
	}
	return out
}

// liveBindings returns the bindings a evaluates: those made with Bind while no context is pushed, and otherwise the merge of the enabled contexts and those made with Bind after consumption.
func (a *Actions) liveBindings() map[string][]Input {
	if len(a.contexts) == 0 {
		return a.bindings
	}
	return a.live
}

func (a *Actions) anyLayerHasMeta() bool {
	if len(a.bindingMeta) > 0 {
		return true
	}
	for _, c := range a.contexts {
		if c.enabled && len(c.actionBindings) > 0 {
			return true
		}
	}
	return false
}

// rebuildLive recomputes a.live from the enabled contexts, in precedence order, and then the bindings made with Bind, dropping every Input that a layer of higher precedence binds.
func (a *Actions) rebuildLive() {
	hasMeta := a.anyLayerHasMeta()
	if len(a.contexts) == 0 {
		a.live = nil
		if !hasMeta {
			a.rebuildTriggerState(nil)
			return
		}
		liveMeta := make(map[string][]ActionBinding, len(a.bindings))
		for _, name := range slices.Sorted(maps.Keys(a.bindings)) {
			if meta := a.bindingMeta[name]; len(meta) > 0 {
				liveMeta[name] = cloneActionBindings(meta)
			} else {
				list := a.bindings[name]
				out := make([]ActionBinding, len(list))
				for i, in := range list {
					out[i] = ActionBinding{Input: in}
				}
				liveMeta[name] = out
			}
		}
		a.rebuildTriggerState(liveMeta)
		return
	}

	live := make(map[string][]Input)
	var liveMeta map[string][]ActionBinding
	if hasMeta {
		liveMeta = make(map[string][]ActionBinding)
	}
	var claimed []Input
	layer := func(b map[string][]Input, meta map[string][]ActionBinding) {
		var added []Input
		for _, name := range slices.Sorted(maps.Keys(b)) {
			rich := meta[name]
			inputs := b[name]
			if len(rich) > 0 {
				for _, ab := range rich {
					if slices.Contains(claimed, ab.Input) {
						continue
					}
					if !slices.Contains(live[name], ab.Input) {
						live[name] = append(live[name], ab.Input)
					}
					if hasMeta {
						dup := false
						for _, existing := range liveMeta[name] {
							if equalActionBinding(existing, ab) {
								dup = true
								break
							}
						}
						if !dup {
							liveMeta[name] = append(liveMeta[name], cloneActionBinding(ab))
						}
					}
					added = append(added, ab.Input)
				}
				continue
			}
			for _, in := range inputs {
				if slices.Contains(claimed, in) || slices.Contains(live[name], in) {
					continue
				}
				live[name] = append(live[name], in)
				if hasMeta {
					liveMeta[name] = append(liveMeta[name], ActionBinding{Input: in})
				}
				added = append(added, in)
			}
		}
		// Bindings in the same layer share an Input, as Bind does, so claims apply only to the layers below.
		claimed = append(claimed, added...)
	}
	for _, c := range a.contexts {
		if c.enabled {
			layer(c.bindings, c.actionBindings)
		}
	}
	layer(a.bindings, a.bindingMeta)
	a.live = live
	a.rebuildTriggerState(liveMeta)
}

// contextsChanged rebuilds the live bindings after a context change, given the live bindings from before it, and resamples every action without latching a press, as Bind does, forgetting the state of actions that are no longer bound.
func (a *Actions) contextsChanged(before map[string][]Input) {
	a.rebuildLive()
	now := a.liveBindings()
	for name := range before {
		if _, ok := now[name]; !ok {
			delete(a.rawActive, name)
			delete(a.latched, name)
		}
	}
	if len(now) > 0 && a.rawActive == nil {
		a.rawActive = make(map[string]bool, len(now))
	}
	for name := range now {
		a.rawActive[name] = a.activeNow(name)
	}
	a.wake()
}
