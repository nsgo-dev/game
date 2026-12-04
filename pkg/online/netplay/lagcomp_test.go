package netplay

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/physics"
	"github.com/nsgo-dev/game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo/core"
)

func TestLagCompensatorRaycast2DRewindsAndExcludesShooter(t *testing.T) {
	l := NewLagCompensator(LagCompensationConfig{MaxTicks: 4})
	l.Record(10, []HitVolume2D{{Entity: 1, Shape: physics.CircleShape(physics.Circle{X: 0, Y: 0, R: 1})}, {Entity: 2, Shape: physics.CircleShape(physics.Circle{X: 5, Y: 0, R: 1})}}, nil)
	l.Record(11, []HitVolume2D{{Entity: 1, Shape: physics.CircleShape(physics.Circle{X: 0, Y: 0, R: 1})}, {Entity: 2, Shape: physics.CircleShape(physics.Circle{X: 7, Y: 0, R: 1})}}, nil)
	r, hits := l.Raycast2D(9, 10, 0.5, 1, core.Point{X: -10, Y: 0}, core.Point{X: 10, Y: 0})
	if r.Clamped || r.Tick != 10 || len(hits) != 1 || hits[0].Entity != 2 {
		t.Fatalf("rewound 2D ray = %+v, hits=%+v", r, hits)
	}
	if hits[0].Hit.T < .7 || hits[0].Hit.T > .8 {
		t.Fatalf("interpolated hit T = %v", hits[0].Hit.T)
	}
}

func TestLagCompensatorClampsPeerAndHistory(t *testing.T) {
	l := NewLagCompensator(LagCompensationConfig{MaxTicks: 3})
	for tick := uint32(1); tick <= 5; tick++ {
		l.Record(tick, []HitVolume2D{{Entity: 2, Shape: physics.CircleShape(physics.Circle{X: float32(tick), R: 1})}}, nil)
	}
	l.SetPeerMaxRewind(7, 1)
	r, hits := l.Raycast2D(7, 1, 0, 0, core.Point{X: 0, Y: 0}, core.Point{X: 10, Y: 0})
	if !r.Clamped || r.Tick != 4 || len(hits) == 0 {
		t.Fatalf("clamped rewind = %+v, hits=%v", r, hits)
	}
}

func TestLagCompensatorRaycast3D(t *testing.T) {
	l := NewLagCompensator(LagCompensationConfig{MaxTicks: 4})
	l.Record(3, nil, []HitVolume3D{{Entity: 2, Shape: physics3d.SphereShape(physics3d.Sphere{Center: physics3d.Vec3{X: 5}, Radius: 1})}})
	r, hits := l.Raycast3D(1, 3, 0, 1, physics3d.Ray{Origin: physics3d.Vec3{}, Dir: physics3d.Vec3{X: 1}, MaxDist: 10})
	if r.Clamped || len(hits) != 1 || hits[0].Entity != 2 {
		t.Fatalf("3D ray = %+v, hits=%+v", r, hits)
	}
}

func TestLagCompensatorOverlap2D(t *testing.T) {
	l := NewLagCompensator(LagCompensationConfig{MaxTicks: 2})
	l.Record(1, []HitVolume2D{{Entity: 4, Shape: physics.CircleShape(physics.Circle{X: 2, R: 1})}}, nil)
	_, hits := l.Overlap2D(1, 1, 0, 0, physics.CircleShape(physics.Circle{X: 2.5, R: 1}))
	if len(hits) != 1 || hits[0].Entity != 4 || !hits[0].Contact.Hit {
		t.Fatalf("overlap = %+v", hits)
	}
}
