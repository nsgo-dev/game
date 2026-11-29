package anim3d_test

import (
	"github.com/nsgo-dev/game/pkg/anim3d"
	"testing"
)

func TestModifierStackInfluence(t *testing.T) {
	p := anim3d.NewPose(1)
	s := anim3d.NewModifierStack(anim3d.PoseModifierFunc(func(p *anim3d.Pose, _ float32) { p.Joints[0].Pos.X = 4 }))
	s.SetInfluence(0, 0)
	if s.Apply(p, 0).Joints[0].Pos.X != 0 {
		t.Fatal("zero influence applied")
	}
	s.SetInfluence(0, 1)
	if s.Apply(p, 0).Joints[0].Pos.X != 4 {
		t.Fatal("modifier missing")
	}
	s.SetInfluence(0, 0.25)
	if got := s.Apply(p, 0).Joints[0].Pos.X; got != 1 {
		t.Fatalf("influence 0.25 gave X = %v, want 1 (a quarter of the way to 4)", got)
	}
	if p.Joints[0].Pos.X != 0 {
		t.Fatal("Apply changed its input pose")
	}
}
