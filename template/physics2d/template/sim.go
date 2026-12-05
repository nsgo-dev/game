package main

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/game/pkg/physics"
	"github.com/nsgo-dev/nsgo/core"
)

// The range of an aim: the angle above the horizon in degrees and the power in percent of the slingshot's launch speed.
const (
	minAngle = 0
	maxAngle = 85
	minPower = 20
	maxPower = 100
)

// ballLinearDamping and ballAngularDamping slow a rolling ball, a target's or the projectile's once it has struck something, the rolling resistance the solver does not model.
const (
	ballLinearDamping  = 0.4
	ballAngularDamping = 3
)

// calmSpeed and calmSpin are the speed in units per second and the spin in radians per second under which a body counts as at rest, physics.DefaultSleepLinearThreshold and physics.DefaultSleepAngularThreshold; calmTime is how long every body must stay under them, physics.DefaultTimeToSleep.
const (
	calmSpeed = physics.DefaultSleepLinearThreshold
	calmSpin  = physics.DefaultSleepAngularThreshold
	calmTime  = physics.DefaultTimeToSleep
)

// outMargin is how far past the stage's sides or below its bottom a body may go before it counts as knocked off the stage.
const outMargin = 200

// Status is whether a level is being played, won or lost.
type Status uint8

const (
	// Playing is a level with targets standing and a launch to come or a shot under way.
	Playing Status = iota
	// Won is a level whose targets are all cleared.
	Won
	// Lost is a level with its launches spent, the world at rest and a target standing.
	Lost
)

// Aim is where a launch goes: Angle degrees above the horizon, toward the targets on the right, at Power percent of the launch speed. Aims are whole numbers, so a drag, a stick and the keys that give the same numbers launch the same shot.
type Aim struct {
	Angle int
	Power int
}

// clamped returns a with its angle and power in range.
func (a Aim) clamped() Aim {
	return Aim{Angle: min(max(a.Angle, minAngle), maxAngle), Power: min(max(a.Power, minPower), maxPower)}
}

// String names a as the playtest bot's move does: a35p80.
func (a Aim) String() string { return fmt.Sprintf("a%dp%d", a.Angle, a.Power) }

// velocity returns the launch velocity of a under t.
func (a Aim) velocity(t *Tuning) (vx, vy float64) {
	rad := float64(a.Angle) * math.Pi / 180
	speed := t.Slingshot.LaunchSpeed * float64(a.Power) / 100
	return speed * math.Cos(rad), -speed * math.Sin(rad)
}

// piece is a body a level placed, with what it is made of.
type piece struct {
	def      *Body
	material *Material
	body     *physics.RigidBody
	// gone is set once the piece broke or left the stage, and its body left the world.
	gone bool
}

// Burst is something the step broke, for the view to draw: a piece that shattered, or a joint that snapped.
type Burst struct {
	X, Y   float32
	Target bool
	Joint  bool
	// Material is the broken piece's, or nil for a joint.
	Material *Material
}

// Sim is a level's simulation: a physics.RigidWorld holding the ground, the level's bodies and joints and the launched projectile, stepped at a fixed rate. It knows nothing of the screen, so the game, its tests and the playtest bot all play the same level the same way.
type Sim struct {
	Level  *Level
	Tuning *Tuning
	World  *physics.RigidWorld

	pieces     []*piece
	byBody     map[*physics.RigidBody]*piece
	ground     *physics.RigidBody
	projectile *physics.RigidBody
	// joints are the level's joints, nil once broken or once a body they tie is gone, in level order.
	joints []physics.Joint

	// Launched is how many projectiles were launched.
	Launched int
	// Steps is how many steps passed since the last launch.
	Steps int
	// TargetsLeft is how many targets still stand.
	TargetsLeft int
	// Score is the points for broken pieces and cleared targets, without the bonus for launches left.
	Score int
	// JointsBroken is how many joints snapped.
	JointsBroken int
	// Bursts are what the last Step broke.
	Bursts []Burst
	// resting reports that the world was at rest after the last step: every moving body asleep, or calm for calmTime.
	resting bool
	// calmSteps counts the steps every moving body has been asleep or calm.
	calmSteps int
	// struck is set once the projectile has hit something.
	struck bool
	// settleSteps is how many steps the last settle took.
	settleSteps int
}

// NewSim builds level l's world from t's materials and steps it untouched until it rests, so play starts from a settled stage.
func NewSim(l *Level, t *Tuning) *Sim {
	w := t.World
	s := &Sim{
		Level:  l,
		Tuning: t,
		World: &physics.RigidWorld{
			GravityY: float32(w.Gravity),
			Substeps: w.Substeps,
		},
		byBody:      map[*physics.RigidBody]*piece{},
		TargetsLeft: l.Targets(),
	}
	groundH := float32(w.Height - w.GroundY + outMargin)
	s.ground = physics.NewStaticRigidBox(float32(w.Width)/2, float32(w.GroundY)+groundH/2, float32(w.Width), groundH)
	s.ground.Friction = 0.9
	s.ground.Tag = "ground"
	s.World.AddBody(s.ground)
	ids := map[string]*physics.RigidBody{}
	for i := range l.Bodies {
		def := &l.Bodies[i]
		m := t.Material(def.Material)
		b := newBody(def, m)
		p := &piece{def: def, material: m, body: b}
		s.pieces = append(s.pieces, p)
		s.byBody[b] = p
		if def.ID != "" {
			ids[def.ID] = b
		}
		s.World.AddBody(b)
	}
	for _, jd := range l.Joints {
		a, b := ids[jd.A], ids[jd.B]
		at := core.Point{X: core.Points(jd.At[0]), Y: core.Points(jd.At[1])}
		var j physics.Joint
		switch jd.Kind {
		case jointDistance:
			to := core.Point{X: core.Points(jd.To[0]), Y: core.Points(jd.To[1])}
			dj := physics.NewDistanceJoint(a, b, a.WorldToLocal(at), b.WorldToLocal(to), 0)
			dj.BreakForce = float32(jd.BreakForce)
			j = dj
		case jointRevolute:
			rj := physics.NewRevoluteJoint(a, b, at)
			rj.BreakForce = float32(jd.BreakForce)
			j = rj
		}
		s.joints = append(s.joints, j)
		s.World.AddJoint(j)
	}
	s.Settle()
	s.Steps = 0
	return s
}

// newBody returns the rigid body def describes, made of m.
func newBody(def *Body, m *Material) *physics.RigidBody {
	x, y := float32(def.At[0]), float32(def.At[1])
	w, h := float32(def.Size[0]), float32(def.Size[1])
	angle := float32(float64(def.Angle) * math.Pi / 180)
	// A fixed body is built with no mass, which makes it static.
	density := m.Density
	if def.Fixed {
		density = 0
	}
	var b *physics.RigidBody
	switch def.Shape {
	case shapeBall:
		r := w / 2
		b = physics.NewRigidCircle(x, y, r, mass(density, math.Pi*float64(r)*float64(r)))
		// Nothing slows a rolling ball but damping, so a ball knocked over comes to rest rather than creeping along the ground.
		b.LinearDamping = ballLinearDamping
		b.AngularDamping = ballAngularDamping
	case shapeWedge:
		hw, hh := core.Points(w/2), core.Points(h/2)
		pts := []core.Point{{X: -hw, Y: hh}, {X: hw, Y: hh}, {X: 0, Y: -hh}}
		s, c := math.Sincos(float64(angle))
		for i, p := range pts {
			px, py := float64(p.X), float64(p.Y)
			pts[i] = core.Point{X: core.Points(float64(x) + px*c - py*s), Y: core.Points(float64(y) + px*s + py*c)}
		}
		poly, _ := physics.NewPolygon(pts, 0)
		b = physics.NewRigidBody(physics.PolygonShape(poly), mass(density, float64(w)*float64(h)/2))
	default:
		b = physics.NewRigidBox(x, y, w, h, mass(density, float64(w)*float64(h)))
		b.Angle = angle
	}
	b.Friction = float32(m.Friction)
	b.Restitution = float32(m.Restitution)
	b.Tag = m.Name
	return b
}

// mass returns the mass of area square units at density, which is per thousand square units.
func mass(density, area float64) float32 { return float32(density * area / 1000) }

// stepTime returns one fixed step of t's world.
func (t *Tuning) stepTime() time.Duration { return time.Second / time.Duration(t.World.StepRate) }

// Step advances the world one fixed step, breaks the pieces struck harder than their material's break speed, and clears the bodies that left the stage.
func (s *Sim) Step() {
	s.Bursts = s.Bursts[:0]
	s.World.Step(s.Tuning.stepTime())
	s.Steps++
	var broken []*piece
	for _, ev := range s.World.ContactEvents() {
		if ev.Kind != physics.ContactBegin {
			continue
		}
		if s.projectile != nil && !s.struck && (ev.BodyA == s.projectile || ev.BodyB == s.projectile) {
			s.strike()
		}
		for _, b := range [2]*physics.RigidBody{ev.BodyA, ev.BodyB} {
			p := s.byBody[b]
			if p == nil || p.gone || p.def.Fixed || p.material.BreakSpeed <= 0 || float64(ev.ApproachSpeed) < p.material.BreakSpeed {
				continue
			}
			p.gone = true
			broken = append(broken, p)
		}
	}
	for _, ev := range s.World.JointBreakEvents() {
		for i, j := range s.joints {
			if j == ev.Joint {
				s.joints[i] = nil
			}
		}
		s.JointsBroken++
		x, y := (ev.BodyA.X+ev.BodyB.X)/2, (ev.BodyA.Y+ev.BodyB.Y)/2
		s.Bursts = append(s.Bursts, Burst{X: x, Y: y, Joint: true})
	}
	for _, p := range broken {
		s.Bursts = append(s.Bursts, Burst{X: p.body.X, Y: p.body.Y, Target: p.def.Target, Material: p.material})
		s.remove(p)
	}
	w := s.Tuning.World
	out := func(b *physics.RigidBody) bool {
		return b.X < -outMargin || b.X > float32(w.Width+outMargin) || b.Y > float32(w.Height+outMargin)
	}
	for _, p := range s.pieces {
		if !p.gone && !p.def.Fixed && out(p.body) {
			p.gone = true
			s.remove(p)
		}
	}
	if s.projectile != nil && out(s.projectile) {
		s.World.RemoveBody(s.projectile)
		s.projectile = nil
	}
	asleep, calm := s.stillness()
	if calm {
		s.calmSteps++
	} else {
		s.calmSteps = 0
	}
	s.resting = asleep || float64(s.calmSteps) >= calmTime*float64(s.Tuning.World.StepRate)
}

// strike ends the projectile's flight once it hits something: it stops being swept as a bullet and rolls to a stop like a target.
//
// A Bullet that comes to rest on or against other bodies keeps gaining speed from gravity while the sweep holds it in place, so it never sleeps; the sweep only matters in flight, where the projectile is fast enough to pass through a thin block.
func (s *Sim) strike() {
	s.struck = true
	s.projectile.Bullet = false
	s.projectile.LinearDamping = ballLinearDamping
}

// remove takes p's body and the joints that tie it out of the world, and scores it.
func (s *Sim) remove(p *piece) {
	for i, j := range s.joints {
		if j == nil {
			continue
		}
		a, b := jointBodies(j)
		if a == p.body || b == p.body {
			s.World.RemoveJoint(j)
			s.joints[i] = nil
		}
	}
	s.World.RemoveBody(p.body)
	s.Score += p.material.Points
	if p.def.Target {
		s.TargetsLeft--
	}
}

// jointBodies returns the bodies j ties.
func jointBodies(j physics.Joint) (a, b *physics.RigidBody) {
	switch j := j.(type) {
	case *physics.DistanceJoint:
		return j.A, j.B
	case *physics.RevoluteJoint:
		return j.A, j.B
	}
	return nil, nil
}

// stillness reports whether every moving body is asleep, and whether every one is asleep or moving slower than calmSpeed and calmSpin.
//
// A body hanging from a joint under load may never sleep, as the solver keeps correcting the joint's tiny stretch; calm lets such a world count as at rest too.
func (s *Sim) stillness() (asleep, calm bool) {
	asleep, calm = true, true
	for _, b := range s.World.Bodies {
		if b.Static || b.Sleeping() {
			continue
		}
		asleep = false
		if math.Hypot(float64(b.VX), float64(b.VY)) > calmSpeed || math.Abs(float64(b.AngularVel)) > calmSpin {
			return false, false
		}
	}
	return asleep, calm
}

// Settle steps the world until it rests or the tuning's settle steps run out, and reports whether it rests.
func (s *Sim) Settle() bool {
	start := s.Steps
	for !s.resting && s.Steps-start < s.Tuning.World.SettleSteps && s.Status() != Won {
		s.Step()
	}
	s.settleSteps = s.Steps - start
	return s.resting
}

// Resting reports whether the world was at rest after the last step: every moving body asleep, or every one asleep or calm for calmTime.
func (s *Sim) Resting() bool { return s.resting }

// Ready reports whether the world rests, or has had the tuning's settle steps to, since the last launch: the next launch waits for it, and a level with no launches left is lost once it is.
func (s *Sim) Ready() bool { return s.resting || s.Steps >= s.Tuning.World.SettleSteps }

// Status returns Won once every target is cleared, Lost once the launches are spent and the world is Ready with a target standing, and Playing before.
func (s *Sim) Status() Status {
	switch {
	case s.TargetsLeft == 0:
		return Won
	case s.Launched >= s.Level.Launches && s.Ready():
		return Lost
	}
	return Playing
}

// LaunchesLeft returns how many projectiles are left.
func (s *Sim) LaunchesLeft() int { return s.Level.Launches - s.Launched }

// CanLaunch reports whether a launch may go now: the level is played, a projectile is left and the world is Ready.
func (s *Sim) CanLaunch() bool {
	return s.Status() == Playing && s.Launched < s.Level.Launches && s.Ready()
}

// Launch fires a projectile from the pouch at aim, clearing the last one, and reports whether it could.
func (s *Sim) Launch(aim Aim) bool {
	if !s.CanLaunch() {
		return false
	}
	if s.projectile != nil {
		s.World.RemoveBody(s.projectile)
	}
	t := s.Tuning
	p := t.Projectile
	r := float32(p.Radius)
	b := physics.NewRigidCircle(float32(t.Slingshot.X), float32(t.Slingshot.Y), r, mass(p.Density, math.Pi*float64(r)*float64(r)))
	b.Friction = float32(p.Friction)
	b.Restitution = float32(p.Restitution)
	b.AngularDamping = ballAngularDamping
	// Bullet sweeps the projectile against every body on every step, so at full power it stops at the first block it reaches rather than passing through a thin one.
	b.Bullet = true
	b.Tag = "projectile"
	vx, vy := aim.clamped().velocity(t)
	b.ApplyImpulse(b.Mass*float32(vx), b.Mass*float32(vy))
	s.World.AddBody(b)
	s.projectile = b
	s.struck = false
	s.Launched++
	s.Steps = 0
	s.resting = false
	s.calmSteps = 0
	return true
}

// Play launches at aim and steps until the shot is over: the targets are cleared or the world is Ready. It reports whether the launch went.
func (s *Sim) Play(aim Aim) bool {
	if !s.Launch(aim) {
		return false
	}
	for s.Status() != Won && !s.Ready() {
		s.Step()
	}
	return true
}

// FinalScore returns the score with a bonus of 1000 for each launch left on a win.
func (s *Sim) FinalScore() int {
	if s.Status() == Won {
		return s.Score + 1000*s.LaunchesLeft()
	}
	return s.Score
}

// Checksum returns the world's physics.RigidWorld.Checksum, which two runs that played the same launches share.
func (s *Sim) Checksum() uint64 { return s.World.Checksum() }

// Projectile returns the launched projectile while it is on the stage, or nil.
func (s *Sim) Projectile() *physics.RigidBody { return s.projectile }

// Preview returns points along the path a launch at aim would take, computed with the world's gravity and substeps, every third step until it reaches the ground or n points.
func (s *Sim) Preview(aim Aim, n int) []core.Point {
	t := s.Tuning
	vx, vy := aim.clamped().velocity(t)
	x, y := float64(t.Slingshot.X), float64(t.Slingshot.Y)
	sub := t.stepTime().Seconds() / float64(t.World.Substeps)
	pts := make([]core.Point, 0, n)
	for step := 1; len(pts) < n; step++ {
		for range t.World.Substeps {
			vy += t.World.Gravity * sub
			x += vx * sub
			y += vy * sub
		}
		if y > float64(t.World.GroundY) {
			break
		}
		if step%3 == 0 {
			pts = append(pts, core.Point{X: core.Points(x), Y: core.Points(y)})
		}
	}
	return pts
}
