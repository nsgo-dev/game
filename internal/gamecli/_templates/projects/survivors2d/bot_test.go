package main

import (
	"math"
	"slices"
	"time"
)

// step is one fixed step of the game's loop.
const step = time.Second / 60

// bot plays a run the way a careful player does: it keeps away from the enemies near it, weighted by how close they are, walks to gems, chests and open ground when nothing is close, and takes upgrades in a fixed order of preference. It reads the world directly, and the tests turn what it decides into keys, controller sticks or a finger on the touch stick.
type bot struct {
	// circle is the direction it drifts in when nothing threatens it, turning slowly, so it never stands still in the middle of the horde.
	circle float64
}

// danger is how near an enemy other than the boss must be for the bot to walk away from it, and lootPull how hard a chest or gem in sight draws it.
const (
	danger   = 90
	lootPull = 3
)

// bossRange is how far from the boss the bot fights it, and bossPull how hard it holds that distance.
const (
	bossRange = 70
	bossPull  = 4
)

// decide returns the controls for w's next step.
func (b *bot) decide(w *world) controls {
	h := &w.hero
	var ax, ay float64
	for _, e := range w.enemies {
		if e == w.boss {
			continue
		}
		dx, dy := float64(h.x-e.x), float64(h.y-e.y)
		d := math.Hypot(dx, dy)
		reach := danger + float64(e.kind.Radius)
		if d >= reach || d == 0 {
			continue
		}
		// Closer enemies, and bigger ones, push harder.
		weight := (reach - d) / reach * float64(e.kind.Radius) / d
		ax += dx * weight
		ay += dy * weight
	}
	b.circle += 0.004
	// The boss it fights up close, inside the reach of its aura and blades but out of the boss's own, rather than leaving the bolts to find it through the horde.
	if boss := w.boss; boss != nil && !boss.dead {
		dx, dy := float64(boss.x-h.x), float64(boss.y-h.y)
		if d := math.Hypot(dx, dy); d > 0 {
			pull := bossPull * math.Max(-1, math.Min(1, (d-bossRange)/20))
			ax += dx / d * pull
			ay += dy / d * pull
		}
	}
	// It walks to loot while the enemies near it push less than lootPull, and away from them when they push harder.
	if tx, ty, ok := b.loot(w); ok {
		dx, dy := float64(tx-h.x), float64(ty-h.y)
		if d := math.Hypot(dx, dy); d > 0 {
			ax += dx / d * lootPull
			ay += dy / d * lootPull
		}
	}
	// A slow drift keeps the bot from stopping where pushes cancel out, as they do when it is surrounded, and walks it to open ground when nothing is near.
	push := max(1, math.Hypot(ax, ay))
	ax += 0.3 * math.Cos(b.circle) * push
	ay += 0.3 * math.Sin(b.circle) * push
	l := math.Hypot(ax, ay)
	if l == 0 {
		return controls{}
	}
	// controls take moveY positive up.
	return controls{MoveX: float32(ax / l), MoveY: float32(-ay / l)}
}

// loot returns the nearest chest, or else the nearest gem within sight, to walk to.
func (b *bot) loot(w *world) (x, y float32, ok bool) {
	h := &w.hero
	best := float32(math.MaxFloat32)
	for _, c := range w.chests {
		if d := dist2(h.x, h.y, c.x, c.y); d < best {
			x, y, best, ok = c.x, c.y, d, true
		}
	}
	if ok {
		return x, y, ok
	}
	best = 260 * 260
	for _, g := range w.gems {
		if d := dist2(h.x, h.y, g.x, g.y); d < best {
			x, y, best, ok = g.x, g.y, d, true
		}
	}
	return x, y, ok
}

func dist2(ax, ay, bx, by float32) float32 { return (ax-bx)*(ax-bx) + (ay-by)*(ay-by) }

// preference is the order the bot takes upgrades in: the evolution as soon as it is offered, then the weapons, then the passives.
var preference = []string{"storm", "wand", "blades", "ember", "might", "magnet", "swift"}

// pick returns the index of the choice on w's offer the bot takes.
func (b *bot) pick(w *world) int {
	best, at := len(preference), 0
	for i, c := range w.offer.Choices {
		if p := slices.Index(preference, c.ID); p >= 0 && p < best {
			best, at = p, i
		}
	}
	return at
}
