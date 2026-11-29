package anim3d

import "github.com/nsgo-dev/game/pkg/math3d"

// Modifier applies a post-animation pose correction at a configurable influence.
type Modifier interface{ Apply(pose *Pose, dt float32) }

// ModifierStack applies modifiers in declaration order without owning animation state.
type ModifierStack struct {
	modifiers  []Modifier
	influences []float32
}

// NewModifierStack creates a deterministic post-animation modifier stack.
func NewModifierStack(modifiers ...Modifier) *ModifierStack {
	s := &ModifierStack{modifiers: append([]Modifier(nil), modifiers...), influences: make([]float32, len(modifiers))}
	for i := range s.influences {
		s.influences[i] = 1
	}
	return s
}

// SetInfluence updates a modifier's blend weight in [0,1].
func (s *ModifierStack) SetInfluence(i int, v float32) {
	if s == nil || i < 0 || i >= len(s.influences) {
		return
	}
	s.influences[i] = math3d.Clamp(v, 0, 1)
}

// Apply runs enabled modifiers in order.
func (s *ModifierStack) Apply(pose Pose, dt float32) Pose {
	if s == nil {
		return pose
	}
	out := pose.Clone()
	for i, m := range s.modifiers {
		if m != nil && s.influences[i] > 0 {
			m.Apply(&out, dt)
		}
	}
	return out
}

// PoseModifierFunc adapts a function into a Modifier.
type PoseModifierFunc func(*Pose, float32)

// Apply calls f with the pose and the frame's time step.
func (f PoseModifierFunc) Apply(p *Pose, dt float32) { f(p, dt) }
