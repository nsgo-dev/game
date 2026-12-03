package inventory

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

// Ingredient describes one required input for an Exchange or RecipeDef, matching either one specific item ID or any catalog item carrying Tag (or a child tag under it).
// Exactly one of Item or Tag must be non-empty. Count 0 means 1 (and is written by omitting count in YAML).
type Ingredient struct {
	// Item matches one specific item ID in the catalog; mutually exclusive with Tag.
	Item string `yaml:"item,omitempty"`
	// Tag matches any catalog item carrying this tag or a child tag under it; mutually exclusive with Item.
	Tag string `yaml:"tag,omitempty"`
	// Count is how many matching items are required; 0 means 1.
	Count int `yaml:"count,omitempty" schema:"minimum=1"`
}

// Quantity returns Count, or 1 when Count is 0.
func (in Ingredient) Quantity() int {
	if in.Count <= 0 {
		return 1
	}
	return in.Count
}

func (in Ingredient) matches(cat *Catalog, item string) bool {
	if in.Item != "" {
		return item == in.Item
	}
	if in.Tag == "" {
		return false
	}
	def, ok := cat.def(item)
	return ok && def.HasTag(in.Tag)
}

func (in Ingredient) label() string {
	if in.Item != "" {
		return fmt.Sprintf("item %q", in.Item)
	}
	return fmt.Sprintf("tag %q", in.Tag)
}

// SlotRef identifies one occupied slot in an Exchange's From container list.
type SlotRef struct {
	// Container is the index into Exchange.From (deduplicated in first-seen order).
	Container int
	// Slot is the slot index within that container.
	Slot int
	// Stack is a copy of the stack currently in that slot.
	Stack Stack
}

// MissingInput reports one Exchange.Take entry that could not be satisfied.
type MissingInput struct {
	// Index is the input's position in Exchange.Take.
	Index int
	// Input is the requested Ingredient.
	Input Ingredient
	// Have is how many matching items were available.
	Have int
	// Want is how many were required.
	Want int
	// Missing is Want - Have.
	Missing int
}

// UnfitOutput reports one Exchange.Give stack that could not fit into Exchange.To.
type UnfitOutput struct {
	// Index is the output's position in Exchange.Give.
	Index int
	// Output is the requested output Stack (with item defaults applied).
	Output Stack
	// Fit is how many fit into the destination containers.
	Fit int
	// Want is Output.Count.
	Want int
	// Overflow is Want - Fit.
	Overflow int
}

// TakenStack records items that a Plan consumes from a single slot.
type TakenStack struct {
	// Container is the index into Exchange.From (deduplicated in first-seen order).
	Container int
	// Slot is the slot index within that container.
	Slot int
	// Stack is the item, count and per-stack data removed from that slot.
	Stack Stack
}

// Plan is the dry-run outcome of an Exchange, reporting exactly what inputs are missing, what outputs do not fit, and which stacks would be consumed.
type Plan struct {
	// Missing lists unsatisfied inputs in Exchange.Take order.
	Missing []MissingInput
	// Unfit lists outputs that do not fit in Exchange.Give order.
	Unfit []UnfitOutput
	// Taken lists the exact stacks consumed from From containers (including resolved items and per-stack data for tag inputs).
	Taken []TakenStack
}

// OK reports whether every input is present and every output fits.
func (p Plan) OK() bool {
	return len(p.Missing) == 0 && len(p.Unfit) == 0
}

// Exchange is an atomic multi-container transaction that removes Take inputs from From containers and adds Give outputs into To containers all or nothing.
// When To is empty, outputs are placed into From in order.
type Exchange struct {
	// From lists the containers to consume Take inputs from, in order.
	From []*Container
	// To lists the containers to place Give outputs into, in order; when empty, From is used.
	To []*Container
	// Take lists the required inputs (by item ID or by tag).
	Take []Ingredient
	// Give lists the output stacks to add after Take inputs are removed.
	Give []Stack
	// CompareSlots, when non-nil, orders candidate slots to consume for each input (returning < 0 to consume a before b).
	// When nil, slots are consumed in From container order and from the last slot backwards within each container, matching Container.Remove.
	CompareSlots func(a, b SlotRef) int
}

type exchangeRun struct {
	cat     *Catalog
	reals   []*Container
	shadows []*Container
	fromIdx []int
	toIdx   []int
	plan    Plan
}

// Plan validates e and simulates it on shadow copies without mutating any container, reporting exact missing inputs and outputs that do not fit.
// Structural errors (nil containers, catalog mismatches, unknown items, negative counts or invalid output data) are returned as a non-nil error.
func (e Exchange) Plan() (Plan, error) {
	run, err := e.simulate()
	if err != nil {
		return Plan{}, err
	}
	return run.plan, nil
}

// Apply validates and executes e atomically across all involved containers.
// If any input is missing it returns the Plan and ErrNotEnough; if any output does not fit it returns the Plan and ErrFull. On any error every container is left unchanged.
func (e Exchange) Apply() (Plan, error) {
	run, err := e.simulate()
	if err != nil {
		return Plan{}, err
	}
	if len(run.plan.Missing) > 0 {
		m := run.plan.Missing[0]
		return run.plan, fmt.Errorf("%w: have %d of %s, want %d", ErrNotEnough, m.Have, m.Input.label(), m.Want)
	}
	if len(run.plan.Unfit) > 0 {
		u := run.plan.Unfit[0]
		return run.plan, fmt.Errorf("%w: no room for %d %q (%d overflow)", ErrFull, u.Want, u.Output.Item, u.Overflow)
	}
	for i, real := range run.reals {
		real.slots = run.shadows[i].slots
	}
	return run.plan, nil
}

func (e Exchange) simulate() (*exchangeRun, error) {
	toContainers := e.To
	if len(toContainers) == 0 {
		toContainers = e.From
	}
	if len(e.From) == 0 && len(toContainers) == 0 {
		return nil, errors.New("inventory: exchange needs at least one container")
	}

	var cat *Catalog
	reals := make([]*Container, 0, len(e.From)+len(toContainers))
	shadows := make([]*Container, 0, len(e.From)+len(toContainers))
	indexOf := make(map[*Container]int, len(e.From)+len(toContainers))

	register := func(list []*Container) ([]int, error) {
		idxs := make([]int, 0, len(list))
		seenInList := make(map[*Container]struct{}, len(list))
		for _, c := range list {
			if c == nil || c.catalog == nil {
				return nil, errors.New("inventory: nil container")
			}
			if cat == nil {
				cat = c.catalog
			} else if c.catalog != cat {
				return nil, ErrCatalogMismatch
			}
			if _, dup := seenInList[c]; dup {
				continue
			}
			seenInList[c] = struct{}{}
			idx, ok := indexOf[c]
			if !ok {
				idx = len(reals)
				indexOf[c] = idx
				reals = append(reals, c)
				shadows = append(shadows, c.cloneShadow())
			}
			idxs = append(idxs, idx)
		}
		return idxs, nil
	}

	fromIdx, err := register(e.From)
	if err != nil {
		return nil, err
	}
	toIdx, err := register(toContainers)
	if err != nil {
		return nil, err
	}

	// Validate inputs and schedule exact-item inputs before tag inputs so a tag input does not consume a specific item needed by a later exact-item requirement.
	exactOrder := make([]int, 0, len(e.Take))
	tagOrder := make([]int, 0, len(e.Take))
	for i, in := range e.Take {
		if (in.Item == "" && in.Tag == "") || (in.Item != "" && in.Tag != "") {
			return nil, fmt.Errorf("inventory: exchange input %d must set exactly one of item or tag", i)
		}
		if in.Count < 0 {
			return nil, fmt.Errorf("%w: input %d count %d", ErrInvalidCount, i, in.Count)
		}
		if in.Item != "" {
			if !cat.Has(in.Item) {
				return nil, fmt.Errorf("%w: %q", ErrUnknownItem, in.Item)
			}
			exactOrder = append(exactOrder, i)
		} else {
			if !validName(in.Tag) {
				return nil, fmt.Errorf("inventory: exchange input %d has invalid tag %q", i, in.Tag)
			}
			tagOrder = append(tagOrder, i)
		}
	}

	// Validate and normalize outputs up front so structural errors always fail before planning.
	resolvedGive := make([]Stack, len(e.Give))
	for i, out := range e.Give {
		if out.Item == "" {
			return nil, fmt.Errorf("%w: empty item in output %d", ErrUnknownItem, i)
		}
		def, ok := cat.def(out.Item)
		if !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownItem, out.Item)
		}
		if out.Count < 1 {
			return nil, fmt.Errorf("%w: output %d count %d", ErrInvalidCount, i, out.Count)
		}
		resolved, err := def.resolveData(out.Data)
		if err != nil {
			return nil, fmt.Errorf("output %d: %w", i, err)
		}
		resolvedGive[i] = Stack{Item: out.Item, Count: out.Count, Data: resolved}
	}

	var plan Plan

	// Consume inputs in exact-first, then tag order.
	order := append(exactOrder, tagOrder...)
	for _, idx := range order {
		in := e.Take[idx]
		want := in.Quantity()

		var candidates []SlotRef
		for ci, sidx := range fromIdx {
			sh := shadows[sidx]
			for slot := len(sh.slots) - 1; slot >= 0; slot-- {
				st := sh.slots[slot]
				if st.Empty() || !in.matches(cat, st.Item) {
					continue
				}
				candidates = append(candidates, SlotRef{
					Container: ci,
					Slot:      slot,
					Stack:     st.Clone(),
				})
			}
		}
		if e.CompareSlots != nil && len(candidates) > 1 {
			slices.SortStableFunc(candidates, func(a, b SlotRef) int {
				if c := e.CompareSlots(a, b); c != 0 {
					return c
				}
				if c := cmp.Compare(a.Container, b.Container); c != 0 {
					return c
				}
				return cmp.Compare(b.Slot, a.Slot)
			})
		} else if in.Tag != "" && len(tagOrder) > 1 && len(candidates) > 1 {
			// Prefer items matching fewer tag inputs in this Exchange so single-purpose items (such as coal for fuel) are consumed before dual-purpose items (such as wood that also counts as fuel), breaking ties by container order and slot descending.
			overlap := func(item string) int {
				n := 0
				for _, tidx := range tagOrder {
					if e.Take[tidx].matches(cat, item) {
						n++
					}
				}
				return n
			}
			slices.SortStableFunc(candidates, func(a, b SlotRef) int {
				if c := cmp.Compare(overlap(a.Stack.Item), overlap(b.Stack.Item)); c != 0 {
					return c
				}
				if c := cmp.Compare(a.Container, b.Container); c != 0 {
					return c
				}
				return cmp.Compare(b.Slot, a.Slot)
			})
		}

		need := want
		for _, cand := range candidates {
			if need == 0 {
				break
			}
			sh := shadows[fromIdx[cand.Container]]
			s := &sh.slots[cand.Slot]
			if s.Empty() {
				continue
			}
			take := min(need, s.Count)
			plan.Taken = append(plan.Taken, TakenStack{
				Container: cand.Container,
				Slot:      cand.Slot,
				Stack:     Stack{Item: s.Item, Count: take, Data: s.Data.Clone()},
			})
			s.Count -= take
			need -= take
			if s.Count == 0 {
				*s = Stack{}
			}
		}
		if need > 0 {
			plan.Missing = append(plan.Missing, MissingInput{
				Index:   idx,
				Input:   in,
				Have:    want - need,
				Want:    want,
				Missing: need,
			})
		}
	}
	slices.SortFunc(plan.Missing, func(a, b MissingInput) int {
		return cmp.Compare(a.Index, b.Index)
	})

	// Place outputs into To shadows in order.
	for i, out := range resolvedGive {
		rem := out.Count
		for _, sidx := range toIdx {
			if rem == 0 {
				break
			}
			var err error
			rem, err = shadows[sidx].AddWithData(out.Item, rem, out.Data)
			if err != nil {
				return nil, err
			}
		}
		if rem > 0 {
			plan.Unfit = append(plan.Unfit, UnfitOutput{
				Index:    i,
				Output:   out.Clone(),
				Fit:      out.Count - rem,
				Want:     out.Count,
				Overflow: rem,
			})
		}
	}

	return &exchangeRun{
		cat:     cat,
		reals:   reals,
		shadows: shadows,
		fromIdx: fromIdx,
		toIdx:   toIdx,
		plan:    plan,
	}, nil
}

func (c *Container) cloneShadow() *Container {
	slots := make([]Stack, len(c.slots))
	for i, s := range c.slots {
		slots[i] = s.Clone()
	}
	return &Container{catalog: c.catalog, slots: slots}
}
