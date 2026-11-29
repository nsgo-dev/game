package anim3d

import "github.com/nsgo-dev/game/pkg/math3d"

// Modifier applies a post-animation pose correction at a configurable influence.
type Modifier interface{ Apply(pose *Pose, dt float32) }

// ModifierStack applies modifiers in declaration order without owning animation state. It reuses a scratch pose between calls, so one stack is not safe for concurrent use.
type ModifierStack struct {
	modifiers  []Modifier
	influences []float32
	// before holds the pose a partially weighted modifier started from, reused across calls.
	before []math3d.Transform
}

// NewModifierStack creates a deterministic post-animation modifier stack.
func NewModifierStack(modifiers ...Modifier) *ModifierStack {
	s := &ModifierStack{modifiers: append([]Modifier(nil), modifiers...), influences: make([]float32, len(modifiers))}
	for i := range s.influences {
		s.influences[i] = 1
	}
	return s
}

// SetInfluence sets modifier i's blend weight, clamped to [0, 1]: Apply blends each joint from the pose before the modifier (0) to the pose it produces (1). It does nothing for an index out of range or a nil stack.
func (s *ModifierStack) SetInfluence(i int, v float32) {
	if s == nil || i < 0 || i >= len(s.influences) {
		return
	}
	s.influences[i] = math3d.Clamp(v, 0, 1)
}

// Apply returns a copy of pose with the modifiers applied in order, each at its influence: a modifier at influence 0 is skipped, one at 1 sets the pose it produces, and one in between is blended per joint toward its result (translation and scale linearly, rotation by shortest-path slerp). The input pose is not changed.
func (s *ModifierStack) Apply(pose Pose, dt float32) Pose {
	if s == nil {
		return pose
	}
	out := pose.Clone()
	for i, m := range s.modifiers {
		w := s.influences[i]
		if m == nil || w <= 0 {
			continue
		}
		if w >= 1 {
			m.Apply(&out, dt)
			continue
		}
		s.before = append(s.before[:0], out.Joints...)
		m.Apply(&out, dt)
		for j := range min(len(s.before), len(out.Joints)) {
			out.Joints[j] = s.before[j].Lerp(out.Joints[j], w)
		}
	}
	return out
}

// PoseModifierFunc adapts a function into a Modifier.
type PoseModifierFunc func(*Pose, float32)

// Apply calls f with the pose and the frame's time step.
func (f PoseModifierFunc) Apply(p *Pose, dt float32) { f(p, dt) }
