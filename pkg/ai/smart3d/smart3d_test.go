package smart3d_test

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/ai"
	"github.com/nsgo-dev/game/pkg/ai/smart3d"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/tags"
)

func TestSmart3DFindClaimPoseDisableAndSnapshot(t *testing.T) {
	reg := smart3d.New()
	var released []ai.SmartClaim
	reg.SetOnReleased(func(c ai.SmartClaim) {
		released = append(released, c)
		_ = reg.Use(c) // re-entrancy check
	})

	rot := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(math.Pi/2))
	reg.Register(smart3d.Object{
		ID:       "turret",
		Pos:      math3d.Vec3{X: 10, Y: 2, Z: 0},
		Rotation: rot,
		Tags:     []string{"activity.combat"},
		Slots: []smart3d.Slot{
			{ID: "gunner", Offset: math3d.Vec3{X: 0, Y: 0, Z: 2}, Facing: math3d.Vec3{Z: -1}, Tags: []string{"activity.combat.man"}, Behavior: "man_turret"},
		},
	})
	reg.Register(smart3d.Object{
		ID:   "balcony_chair",
		Pos:  math3d.Vec3{X: 10, Y: 20, Z: 0}, // same XZ, high Y -> outside sphere radius 5
		Tags: []string{"activity.rest"},
		Slots: []smart3d.Slot{
			{ID: "seat", Behavior: "sit"},
		},
	})

	// Sphere query excludes high-Y object even though XZ matches.
	got := reg.FindInRadius(math3d.Vec3{X: 10, Y: 2, Z: 0}, 5, smart3d.Query{
		TagQuery: &tags.QueryDoc{All: []tags.QueryTerm{tags.TagTerm("activity.combat")}},
	})
	want := []ai.SmartClaim{{ObjectID: "turret", SlotID: "gunner"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FindInRadius = %v, want %v", got, want)
	}

	// World pose applies quaternion rotation to offset and facing.
	wpos, wface, ok := reg.SlotWorldPose("turret", "gunner")
	if !ok {
		t.Fatal("SlotWorldPose failed")
	}
	if math.Abs(float64(wpos.X-12)) > 1e-4 || math.Abs(float64(wpos.Y-2)) > 1e-4 || math.Abs(float64(wpos.Z)) > 1e-4 {
		t.Fatalf("wpos = %+v, want (12, 2, 0)", wpos)
	}
	if math.Abs(float64(wface.X+1)) > 1e-4 || math.Abs(float64(wface.Y)) > 1e-4 || math.Abs(float64(wface.Z)) > 1e-4 {
		t.Fatalf("wface = %+v, want (-1, 0, 0)", wface)
	}

	// Exclusive claim + snapshot round trip + lease + disable callback.
	c, ok := reg.ClaimWithTimeout("unit1", "turret", "gunner", 3*time.Second)
	if !ok || !reg.Use(c) {
		t.Fatal("ClaimWithTimeout failed")
	}
	if _, ok := reg.Claim("unit2", "turret", "gunner"); ok {
		t.Fatal("second agent claimed held 3D slot")
	}
	snap := reg.Snapshot()
	reg.Disable("turret")
	if len(released) != 1 || released[0] != c {
		t.Fatalf("Disable released = %v, want [%v]", released, c)
	}
	if reg.Use(c) {
		t.Fatal("claim survived Disable")
	}
	reg.Restore(snap)
	if !reg.Use(c) {
		t.Fatal("Restore did not restore 3D claim")
	}
	reg.Step(4 * time.Second)
	if reg.Use(c) {
		t.Fatal("Step did not expire 3D lease")
	}
}

func TestSmart3DGuardsNonFinite(t *testing.T) {
	reg := smart3d.New()
	nan := float32(math.NaN())
	reg.Register(smart3d.Object{ID: "bad", Pos: math3d.Vec3{X: nan}, Slots: []smart3d.Slot{{ID: "s"}}})
	if len(reg.Snapshot().Objects) != 0 {
		t.Fatal("non-finite 3D object registered")
	}
	if got := reg.FindInRadius(math3d.Vec3{X: nan}, 5, smart3d.Query{}); got != nil {
		t.Fatalf("NaN query returned %v", got)
	}
	if got := reg.FindInRadius(math3d.Vec3{}, -1, smart3d.Query{}); got != nil {
		t.Fatalf("negative radius returned %v", got)
	}
}
