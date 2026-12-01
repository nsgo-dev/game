package tags

import (
	"math"
	"slices"
)

type tagEntry struct {
	tag   Tag
	count int
}

// Container holds the active gameplay tags of one entity in a sorted set, with a
// reference count for each tag so multiple sources (effects, items, states) granting
// the same tag do not remove each other's grant.
//
// A zero Container is ready to use and binds to the Registry of the first Tag added to it,
// or can be created bound to a Registry with NewContainer. All query methods (Has,
// HasExact, HasAny, HasAll, Count) run in O(log n) per tag with zero heap allocations.
type Container struct {
	reg     *Registry
	entries []tagEntry
}

// NewContainer returns an empty Container bound to reg.
func NewContainer(reg *Registry) *Container {
	return &Container{reg: reg}
}

// Registry returns the Registry c is bound to, or nil when unbound.
func (c *Container) Registry() *Registry {
	if c == nil {
		return nil
	}
	return c.reg
}

// Add increments the reference count of tag by 1. An invalid tag or a tag from a
// different Registry is ignored.
func (c *Container) Add(tag Tag) {
	c.AddCount(tag, 1)
}

// AddCount increments the reference count of tag by n when n > 0. An invalid tag,
// non-positive n, or a tag from a different Registry is ignored.
func (c *Container) AddCount(tag Tag, n int) {
	if c == nil || n <= 0 || !tag.Valid() {
		return
	}
	if c.reg == nil {
		c.reg = tag.reg
	} else if c.reg != tag.reg {
		return
	}
	idx, found := c.search(tag.id)
	if found {
		if c.entries[idx].count > math.MaxInt-n {
			c.entries[idx].count = math.MaxInt
		} else {
			c.entries[idx].count += n
		}
		return
	}
	c.entries = slices.Insert(c.entries, idx, tagEntry{tag: tag, count: n})
}

// Remove decrements the reference count of tag by 1, removing tag when its count reaches 0.
func (c *Container) Remove(tag Tag) {
	if c == nil || !tag.Valid() || c.reg != tag.reg {
		return
	}
	idx, found := c.search(tag.id)
	if !found {
		return
	}
	if c.entries[idx].count > 1 {
		c.entries[idx].count--
		return
	}
	c.entries = slices.Delete(c.entries, idx, idx+1)
}

// RemoveAll removes tag regardless of its current reference count.
func (c *Container) RemoveAll(tag Tag) {
	if c == nil || !tag.Valid() || c.reg != tag.reg {
		return
	}
	idx, found := c.search(tag.id)
	if !found {
		return
	}
	c.entries = slices.Delete(c.entries, idx, idx+1)
}

// Count returns the current reference count of tag in c, or 0 if not present.
func (c *Container) Count(tag Tag) int {
	if c == nil || !tag.Valid() || c.reg != tag.reg {
		return 0
	}
	idx, found := c.search(tag.id)
	if !found {
		return 0
	}
	return c.entries[idx].count
}

// HasExact reports whether c holds tag itself (ignoring descendants).
func (c *Container) HasExact(tag Tag) bool {
	if c == nil || !tag.Valid() || c.reg != tag.reg {
		return false
	}
	_, found := c.search(tag.id)
	return found
}

// Has reports whether c holds tag or any descendant of tag: holding status.debuff.stun
// matches status.debuff and status, because a child tag implies its parents, while
// holding only status.debuff does not match status.debuff.stun.
func (c *Container) Has(tag Tag) bool {
	if c == nil || !tag.Valid() || c.reg != tag.reg || len(c.entries) == 0 {
		return false
	}
	// Because entries are sorted by DFS pre-order id and tag's subtree is the
	// contiguous interval [tag.id, tag.end], c holds a tag in that subtree iff
	// the first entry with id >= tag.id has id <= tag.end.
	lo, hi := 0, len(c.entries)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if c.entries[mid].tag.id < tag.id {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo < len(c.entries) && c.entries[lo].tag.id <= tag.end
}

// HasAny reports whether c matches at least one tag in tags (using Has).
// It returns false when tags is empty.
func (c *Container) HasAny(tags ...Tag) bool {
	for _, t := range tags {
		if c.Has(t) {
			return true
		}
	}
	return false
}

// HasAll reports whether c matches every tag in tags (using Has).
// It returns true when tags is empty.
func (c *Container) HasAll(tags ...Tag) bool {
	for _, t := range tags {
		if !c.Has(t) {
			return false
		}
	}
	return true
}

// Len returns the number of distinct tags currently held in c.
func (c *Container) Len() int {
	if c == nil {
		return 0
	}
	return len(c.entries)
}

// Clear removes every tag from c while keeping its backing slice capacity.
func (c *Container) Clear() {
	if c == nil {
		return
	}
	clear(c.entries)
	c.entries = c.entries[:0]
}

// Tags returns the tags currently held in c in sorted ID order.
func (c *Container) Tags() []Tag {
	if c == nil || len(c.entries) == 0 {
		return nil
	}
	out := make([]Tag, len(c.entries))
	for i, e := range c.entries {
		out[i] = e.tag
	}
	return out
}

// Clone returns a deep copy of c.
func (c *Container) Clone() *Container {
	if c == nil {
		return nil
	}
	return &Container{
		reg:     c.reg,
		entries: slices.Clone(c.entries),
	}
}

func (c *Container) search(id uint32) (int, bool) {
	lo, hi := 0, len(c.entries)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if c.entries[mid].tag.id < id {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(c.entries) && c.entries[lo].tag.id == id {
		return lo, true
	}
	return lo, false
}
