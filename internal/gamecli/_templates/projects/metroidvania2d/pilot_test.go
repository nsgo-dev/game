package main

import (
	"math"
)

// waypoint is a place the pilot heads for: where the player's feet should be, the center of the box's bottom edge.
type waypoint struct {
	x, y float32
	// dashAt, when not 0, makes the pilot dash once the box's leading edge passes it.
	dashAt float32
}

// The route through the world: the entry's save point, the sealed gate in the shrine, back to climb the hall's ledges into the loft, the feather in the canopy, back down and through the gate the feather opened, the save point beyond it, up the forge's high ledge with the double jump, the ember in the flue, and through the cracked wall with a dash to the heart lantern.
var winRoute = []waypoint{
	{x: 120, y: 352},                // the entry's save point
	{x: 888, y: 352},                // before the shrine's gate, still sealed
	{x: 552, y: 352},                // under the hall's ledges
	{x: 552, y: 320},                // up the ledges
	{x: 552, y: 272},                //
	{x: 540, y: 224},                // the ledge's left end, under the hole's edge
	{x: 504, y: 176},                // out of the hole into the loft
	{x: 72, y: 176},                 // the feather, past the loft's save point and map
	{x: 552, y: 224},                // back down the hole
	{x: 488, y: 352},                // the hall's floor
	{x: 1032, y: 352},               // through the open gate to the save point beyond it
	{x: 1384, y: 352},               // under the forge's high ledge
	{x: 1384, y: 256},               // the high ledge, with the double jump
	{x: 1372, y: 224},               // the ledge's left end, under the hole's edge
	{x: 1336, y: 176},               // out of the hole into the crown
	{x: 1064, y: 176},               // the ember in the flue
	{x: 1800, y: 176, dashAt: 1528}, // through the cracked wall to the heart lantern
}

// pilot plays the world toward a route of waypoints the way a person would with one direction, a jump button and a dash button: it runs toward the next waypoint, jumps over walls, spikes and pits and up to waypoints above it, jumps again in the air when that is not enough, and dashes where the waypoint says. Its decisions depend only on the world, so every device plays the same run.
type pilot struct {
	route []waypoint
	next  int
	// hold counts the steps the jump button stays down; since counts the steps since it went up.
	hold, since int
	dashed      bool

	// What to hold this step: a direction, the jump button and the dash button.
	dir        int
	jump, dash bool
}

func newPilot(route []waypoint) *pilot { return &pilot{route: route} }

// done reports whether the pilot has reached every waypoint.
func (p *pilot) done() bool { return p.next >= len(p.route) }

// decide sets what to hold for w's next step.
func (p *pilot) decide(w *world) {
	if w.director.Transitioning() {
		// The world is frozen while the camera slides: keep holding what was held, as a person's hands would.
		p.dash = false
		return
	}
	b := w.body.Bounds()
	cx, bottom := b.X+b.W/2, b.Bottom()
	grounded := w.mover.ctrl.Body.Grounded
	for !p.done() {
		wp := p.route[p.next]
		if abs32(cx-wp.x) < 3 && abs32(bottom-wp.y) < 3 && grounded {
			p.next++
			p.dashed = false
			continue
		}
		break
	}
	p.dir, p.jump, p.dash = 0, false, false
	if p.done() {
		p.hold = 0
		return
	}
	wp := p.route[p.next]
	dx := wp.x - cx
	switch {
	case dx > 3:
		p.dir = 1
	case dx < -3:
		p.dir = -1
	}
	above, below := bottom-wp.y > 6, wp.y-bottom > 6
	if !grounded && above && abs32(dx) < 72 {
		// Rise straight until the feet clear the waypoint's height, then steer onto it.
		p.dir = 0
	}
	if wp.dashAt != 0 && !p.dashed && p.dir != 0 && ((p.dir > 0 && b.Right() >= wp.dashAt) || (p.dir < 0 && b.X <= wp.dashAt)) {
		p.dash, p.dashed = true, true
	}
	if p.hold > 0 {
		p.hold--
		p.jump = p.hold > 0
		return
	}
	p.since++
	switch {
	case grounded && ((above && abs32(dx) < 72) || obstacleAhead(w, p.dir, !below)):
		p.press(20)
	case !grounded && above && w.body.VY > -30 && w.mover.airJumpsLeft > 0 && p.since > 1:
		p.press(18)
	}
}

// press puts the jump button down for steps steps.
func (p *pilot) press(steps int) {
	p.jump, p.hold, p.since = true, steps, 0
}

// obstacleAhead reports whether there are spikes or a wall just ahead of the player in direction dir, or, when pits counts, a pit; a pilot heading down drops into pits rather than jumping them.
func obstacleAhead(w *world, dir int, pits bool) bool {
	if dir == 0 {
		return false
	}
	b := w.body.Bounds()
	x := b.Right() + 10
	if dir < 0 {
		x = b.X - 10
	}
	col := int(math.Floor(float64(x / w.tile)))
	foot := int((b.Bottom() - 1) / w.tile)
	solid := func(c, r int) bool { return w.grid.TileFlagsAt(c, r) != 0 }
	spikes := func(c, r int) bool {
		return r >= 0 && r < w.rows && c >= 0 && c < w.cols && w.glyphs[r][c] == glyphSpikes
	}
	if solid(col, foot) || spikes(col, foot) || spikes(col, foot+1) {
		return true
	}
	return pits && !solid(col, foot+1)
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
