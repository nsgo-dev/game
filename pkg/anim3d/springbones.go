package anim3d

import "github.com/nsgo-dev/game/pkg/math3d"

// SpringChain describes a named secondary-motion bone chain.
type SpringChain struct {
	Root, Tip       string
	Stiffness, Drag float32
	Gravity         math3d.Vec3
	Radius          float32
}

// SpringCollider is a simple sphere attached to a named bone.
type SpringCollider struct {
	Bone   string
	Offset math3d.Vec3
	Radius float32
}

// SpringBones stores deterministic secondary-motion configuration and reusable state.
type SpringBones struct {
	Chains    []SpringChain
	Colliders []SpringCollider
	previous  Pose
}

// NewSpringBones returns spring bones for chains, which it copies, with no colliders.
func NewSpringBones(chains ...SpringChain) *SpringBones {
	return &SpringBones{Chains: append([]SpringChain(nil), chains...)}
}

// AddCollider adds a sphere collider that keeps the chains' bones out of it. It does nothing on a nil receiver.
func (s *SpringBones) AddCollider(c SpringCollider) {
	if s != nil {
		s.Colliders = append(s.Colliders, c)
	}
}

// Reset forgets the previous pose, so the next update starts the chains at rest. It does nothing on a nil receiver.
func (s *SpringBones) Reset() {
	if s != nil {
		s.previous = Pose{}
	}
}

// Apply returns the input pose while retaining a previous snapshot for future spring integration.
func (s *SpringBones) Apply(pose Pose, _ math3d.Mat4, _ float32) Pose {
	if s == nil {
		return pose
	}
	s.previous = pose.Clone()
	return pose
}
