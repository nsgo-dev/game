package placement

import (
	"cmp"
	"fmt"
	"slices"
)

// Ghost is an object a player is placing or moving, before it is confirmed: where it would go, whether it fits there, and the pointer or finger that positions it. A view draws [Ghost.Check]'s cells green or red over the map and calls [Ghost.Confirm] when the player confirms, with a click or a confirm button. A Ghost changes nothing on its grid until the change Confirm returns is applied.
//
// With a mouse, [Ghost.Hover] puts the ghost's pivot on the cell under the pointer. With touch, a finger that lands on the ghost ([Ghost.Grab]) drags it by the cell it holds ([Ghost.Drag]) and lifting the finger ([Ghost.Drop]) leaves it there for a confirm button, so the finger never hides the cell that decides where the object goes and a lift never places by accident.
//
// A view turns a pointer into a cell through its map: package tileterrain for tilemaps and package gridmapterrain for 3D grid maps.
type Ghost[ID cmp.Ordered] struct {
	grid      *Grid[ID]
	id        ID
	moving    bool
	footprint string
	at        Cell
	rotation  int
	grab      Cell // the held cell minus at, while dragging
	dragging  bool
}

// Ghost returns a ghost of a new object id of footprint at a cell with a rotation. The ghost may start where the object does not fit, and footprint may be one the grid does not declare, which [Ghost.Check] reports. id must not be placed yet: [Ghost.Check] does not look at it, and [Ghost.Confirm] returns ErrDuplicateID when it is.
func (g *Grid[ID]) Ghost(id ID, footprint string, at Cell, rotation int) *Ghost[ID] {
	return &Ghost[ID]{grid: g, id: id, footprint: footprint, at: at, rotation: normalize(rotation, g.cat.lattice.Turns())}
}

// GhostOf returns a ghost that moves the placed object id, starting where the object is. It returns ErrUnknownID when no object has id.
func (g *Grid[ID]) GhostOf(id ID) (*Ghost[ID], error) {
	p, ok := g.objects[id]
	if !ok {
		return nil, fmt.Errorf("%w: %v", ErrUnknownID, id)
	}
	return &Ghost[ID]{grid: g, id: id, moving: true, footprint: p.Footprint, at: p.At, rotation: p.Rotation}, nil
}

// ID returns the ID of the object the ghost places or moves.
func (gh *Ghost[ID]) ID() ID { return gh.id }

// Moving reports whether the ghost moves a placed object rather than placing a new one.
func (gh *Ghost[ID]) Moving() bool { return gh.moving }

// Footprint returns the name of the ghost's footprint.
func (gh *Ghost[ID]) Footprint() string { return gh.footprint }

// At returns the cell the ghost's pivot is on.
func (gh *Ghost[ID]) At() Cell { return gh.at }

// Rotation returns the ghost's rotation, from 0 to the lattice's turns minus one.
func (gh *Ghost[ID]) Rotation() int { return gh.rotation }

// Placement returns where the object would go.
func (gh *Ghost[ID]) Placement() Placement {
	return Placement{Footprint: gh.footprint, At: gh.at, Rotation: gh.rotation}
}

// Check checks the ghost against the grid as it is now: the cells the object would cover, for drawing it, and every problem with going there, for coloring each cell with [Result.Blocked]. A moving ghost is not blocked by the cells its object covers now.
func (gh *Ghost[ID]) Check() Result {
	if gh.moving {
		return gh.grid.CanMove(gh.id, gh.at, gh.rotation)
	}
	return gh.grid.CanPlace(gh.footprint, gh.at, gh.rotation)
}

// Set puts the ghost's pivot on a cell with a rotation, counted modulo the lattice's turns, and ends a drag.
func (gh *Ghost[ID]) Set(at Cell, rotation int) {
	gh.at = at
	gh.rotation = normalize(rotation, gh.grid.cat.lattice.Turns())
	gh.dragging = false
}

// Hover puts the ghost's pivot on c, the cell under a mouse pointer. It does nothing while a finger drags the ghost.
func (gh *Ghost[ID]) Hover(c Cell) {
	if !gh.dragging {
		gh.at = c
	}
}

// Rotate turns the ghost about its pivot to the next rotation its footprint allows, or the turns-th next, counterclockwise when turns is negative; a footprint that allows one rotation, or one the grid does not declare, stays as it is.
func (gh *Ghost[ID]) Rotate(turns int) {
	s, ok := gh.grid.cat.shapes[gh.footprint]
	if !ok || turns == 0 {
		return
	}
	n := len(s.allowed)
	step := 1
	if turns < 0 {
		step, turns = -1, -turns
	}
	r := gh.rotation
	for range turns {
		for i := 1; i <= n; i++ {
			next := normalize(r+i*step, n)
			if s.allowed[next] {
				r = next
				break
			}
		}
	}
	gh.rotation = r
}

// Grab starts dragging the ghost when c, the cell under a finger that just landed, is one of the cells the ghost covers, and reports whether it did. When it did not, the touch is the view's: to pan the map, or to call [Ghost.Set] and bring the ghost under the finger.
func (gh *Ghost[ID]) Grab(c Cell) bool {
	if !slices.Contains(gh.Check().Cells, c) {
		return false
	}
	gh.grab = Cell{c.X - gh.at.X, c.Y - gh.at.Y}
	gh.dragging = true
	return true
}

// Drag moves a grabbed ghost so the cell the finger holds is c, the cell under the finger now. It does nothing when the ghost is not grabbed.
func (gh *Ghost[ID]) Drag(c Cell) {
	if gh.dragging {
		gh.at = Cell{c.X - gh.grab.X, c.Y - gh.grab.Y}
	}
}

// Drop ends a drag, leaving the ghost where it is; placing it is up to [Ghost.Confirm].
func (gh *Ghost[ID]) Drop() { gh.dragging = false }

// Dragging reports whether a finger drags the ghost.
func (gh *Ghost[ID]) Dragging() bool { return gh.dragging }

// Confirm checks the ghost against the grid and returns the change that places or moves its object there, without applying it: record it with an undo history's Do, or call its Apply. It returns what [Grid.PlanPlace] or [Grid.PlanMove] returns when the object does not fit, so a confirm button can stay enabled only while [Ghost.Check] is OK; it also returns ErrDuplicateID when a new object's ID is already placed, which Check does not report.
func (gh *Ghost[ID]) Confirm() (Change[ID], error) {
	if gh.moving {
		return gh.grid.PlanMove(gh.id, gh.at, gh.rotation)
	}
	return gh.grid.PlanPlace(gh.id, gh.footprint, gh.at, gh.rotation)
}
