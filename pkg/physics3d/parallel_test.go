package physics3d

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func assertWorlds3DBitIdentical(t *testing.T, label string, got, want *World) {
	t.Helper()
	if got.Checksum() != want.Checksum() {
		t.Fatalf("%s: checksum %#x != %#x", label, got.Checksum(), want.Checksum())
	}
	if len(got.bodies) != len(want.bodies) {
		t.Fatalf("%s: body count %d != %d", label, len(got.bodies), len(want.bodies))
	}
	for i := range want.bodies {
		gb, wb := got.bodies[i], want.bodies[i]
		if math.Float32bits(gb.Pos.X) != math.Float32bits(wb.Pos.X) ||
			math.Float32bits(gb.Pos.Y) != math.Float32bits(wb.Pos.Y) ||
			math.Float32bits(gb.Pos.Z) != math.Float32bits(wb.Pos.Z) ||
			math.Float32bits(gb.Rot.X) != math.Float32bits(wb.Rot.X) ||
			math.Float32bits(gb.Rot.Y) != math.Float32bits(wb.Rot.Y) ||
			math.Float32bits(gb.Rot.Z) != math.Float32bits(wb.Rot.Z) ||
			math.Float32bits(gb.Rot.W) != math.Float32bits(wb.Rot.W) ||
			math.Float32bits(gb.Vel.X) != math.Float32bits(wb.Vel.X) ||
			math.Float32bits(gb.Vel.Y) != math.Float32bits(wb.Vel.Y) ||
			math.Float32bits(gb.Vel.Z) != math.Float32bits(wb.Vel.Z) ||
			math.Float32bits(gb.AngVel.X) != math.Float32bits(wb.AngVel.X) ||
			math.Float32bits(gb.AngVel.Y) != math.Float32bits(wb.AngVel.Y) ||
			math.Float32bits(gb.AngVel.Z) != math.Float32bits(wb.AngVel.Z) ||
			gb.Sleeping != wb.Sleeping {
			t.Fatalf("%s: body %d differs:\ngot  pos=%v rot=%v vel=%v ang=%v sleep=%v\nwant pos=%v rot=%v vel=%v ang=%v sleep=%v",
				label, i,
				gb.Pos, gb.Rot, gb.Vel, gb.AngVel, gb.Sleeping,
				wb.Pos, wb.Rot, wb.Vel, wb.AngVel, wb.Sleeping,
			)
		}
	}
	if len(got.ContactEvents()) != len(want.ContactEvents()) {
		t.Fatalf("%s: contact events %d != %d", label, len(got.ContactEvents()), len(want.ContactEvents()))
	}
	if len(got.JointBreakEvents()) != len(want.JointBreakEvents()) {
		t.Fatalf("%s: joint break events %d != %d", label, len(got.JointBreakEvents()), len(want.JointBreakEvents()))
	}
	gb, err := json.Marshal(got.Save())
	if err != nil {
		t.Fatal(err)
	}
	wb, err := json.Marshal(want.Save())
	if err != nil {
		t.Fatal(err)
	}
	if string(gb) != string(wb) {
		t.Fatalf("%s: serialized snapshot differs", label)
	}
}

func buildMixedIslands3D(workers int) *World {
	w := NewWorld()
	w.Workers = workers
	w.AddBody(NewStaticBody(
		BoxShape(Box{HalfExtents: Vec3{X: 200, Y: 0.5, Z: 200}}),
		Vec3{Y: -0.5},
	))

	unitBox := BoxShape(Box{HalfExtents: Vec3{X: 0.5, Y: 0.5, Z: 0.5}})
	sphere := SphereShape(Sphere{Radius: 0.5})
	capsule := CapsuleShape(Capsule{A: Vec3{Y: -0.25}, B: Vec3{Y: 0.25}, Radius: 0.25})

	// 12 independent stacks of mixed shapes.
	for col := range 12 {
		x := float32(col%4) * 3.0
		z := float32(col/4) * 3.0
		for row := range 4 {
			y := 0.5 + float32(row)*1.02
			var shape Shape
			switch (col + row) % 3 {
			case 0:
				shape = unitBox
			case 1:
				shape = sphere
			default:
				shape = capsule
			}
			b := NewDynamicBody(shape, Vec3{X: x, Y: y, Z: z}, 1)
			w.AddBody(b)
		}
	}

	// 4 independent articulated joint islands (distance, ball, hinge, breakable).
	for i := range 4 {
		x := 20 + float32(i)*4
		anchor := w.AddBody(NewStaticBody(unitBox, Vec3{X: x, Y: 8, Z: 0}))
		prev := anchor
		for link := range 3 {
			b := w.AddBody(NewDynamicBody(unitBox, Vec3{X: x + float32(link+1)*1.2, Y: 8, Z: 0}, 1))
			switch i {
			case 0:
				w.AddJoint(NewDistanceJoint(prev, b, Vec3{X: 0.6}, Vec3{X: -0.6}, 0, 0))
			case 1:
				w.AddJoint(NewBallJoint(prev, b, Vec3{X: 0.6}, Vec3{X: -0.6}))
			case 2:
				hj := NewHingeJoint(prev, b, Vec3{X: 0.6}, Vec3{X: -0.6}, Vec3{Z: 1})
				if link == 0 {
					hj.MotorTargetVel = 1.2
					hj.MotorMaxTorque = 15
				}
				w.AddJoint(hj)
			default:
				dj := NewDistanceJoint(prev, b, Vec3{X: 0.6}, Vec3{X: -0.6}, 0, 0)
				if link == 0 {
					dj.BreakForce = 25
				}
				w.AddJoint(dj)
			}
			prev = b
		}
	}

	// Moving kinematic platform carrying a small stack + area trigger + bullet.
	kinDef := NewDynamicBody(BoxShape(Box{HalfExtents: Vec3{X: 2, Y: 0.25, Z: 2}}), Vec3{X: -10, Y: 1, Z: 0}, 1)
	kinDef.Kinematic = true
	kinDef.Vel = Vec3{X: 0.5}
	w.AddBody(kinDef)
	w.AddBody(NewDynamicBody(unitBox, Vec3{X: -10, Y: 1.75, Z: 0}, 1))
	w.AddBody(NewDynamicBody(unitBox, Vec3{X: -10, Y: 2.75, Z: 0}, 1))

	trig := NewStaticBody(BoxShape(Box{HalfExtents: Vec3{X: 3, Y: 3, Z: 3}}), Vec3{X: 0, Y: 2, Z: 0})
	trig.IsTrigger = true
	trig.Area = AreaSettings{GravityMode: AreaOverrideCombine, Gravity: Vec3{Y: 2.0}}
	w.AddBody(trig)

	bulletDef := NewDynamicBody(SphereShape(Sphere{Radius: 0.2}), Vec3{X: -4, Y: 1.5, Z: 0}, 0.5)
	bulletDef.Bullet = true
	bulletDef.Vel = Vec3{X: 40}
	w.AddBody(bulletDef)

	return w
}

func TestWorld3DWorkersBitIdentical(t *testing.T) {
	const dt = time.Second / 60

	t.Run("mixed_islands_joints_kinematic_ccd", func(t *testing.T) {
		run := func(workers int) *World {
			w := buildMixedIslands3D(workers)
			for range 60 {
				w.Step(dt)
			}
			return w
		}
		ref := run(1)
		for _, workers := range []int{-1, 0, 2, 4, 8, 1 << 20} {
			got := run(workers)
			assertWorlds3DBitIdentical(t, "mixed_3d", got, ref)
		}
	})

	t.Run("single_substep_breakable_joints", func(t *testing.T) {
		run := func(workers int) *World {
			w := buildMixedIslands3D(workers)
			w.Substeps = 1
			for range 45 {
				w.Step(dt)
			}
			return w
		}
		ref := run(1)
		for _, workers := range []int{2, 8} {
			got := run(workers)
			assertWorlds3DBitIdentical(t, "single_substep_3d", got, ref)
		}
	})

	t.Run("sleeping_and_waking_islands", func(t *testing.T) {
		unitBox := BoxShape(Box{HalfExtents: Vec3{X: 0.5, Y: 0.5, Z: 0.5}})
		run := func(workers int) *World {
			w := NewWorld()
			w.Workers = workers
			w.AddBody(NewStaticBody(BoxShape(Box{HalfExtents: Vec3{X: 50, Y: 0.5, Z: 50}}), Vec3{Y: -0.5}))
			for col := range 6 {
				x := float32(col) * 3.0
				for row := range 3 {
					w.AddBody(NewDynamicBody(unitBox, Vec3{X: x, Y: 0.5 + float32(row), Z: 0}, 1))
				}
			}
			for range 120 {
				w.Step(dt)
			}
			// Drop a striker onto column 2 only.
			striker := NewDynamicBody(unitBox, Vec3{X: 6, Y: 5, Z: 0}, 2)
			striker.Vel = Vec3{Y: -4}
			w.AddBody(striker)
			for range 60 {
				w.Step(dt)
			}
			return w
		}
		ref := run(1)
		for _, workers := range []int{2, 8} {
			got := run(workers)
			assertWorlds3DBitIdentical(t, "sleeping_waking_3d", got, ref)
		}
	})
}

func TestWorld3DSleepingBroadphaseParityWithBruteForce(t *testing.T) {
	const dt = time.Second / 60
	unitBox := BoxShape(Box{HalfExtents: Vec3{X: 0.5, Y: 0.5, Z: 0.5}})
	build := func(bruteForce bool) (*World, *Body) {
		w := NewWorld()
		w.bp.bruteForce = bruteForce
		floor := w.AddBody(NewStaticBody(BoxShape(Box{HalfExtents: Vec3{X: 50, Y: 0.5, Z: 50}}), Vec3{Y: -0.5}))
		for col := range 6 {
			x := float32(col) * 2.5
			for row := range 3 {
				w.AddBody(NewDynamicBody(unitBox, Vec3{X: x, Y: 0.5 + float32(row), Z: 0}, 1))
			}
		}
		return w, floor
	}
	wBP, floorBP := build(false)
	wBF, floorBF := build(true)

	// Settle into sleep.
	for range 120 {
		wBP.Step(dt)
		wBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "settled_sleep", wBP, wBF)

	// Step while fully asleep.
	for range 10 {
		wBP.Step(dt)
		wBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "asleep_steps", wBP, wBF)

	// Drop a dynamic striker onto one sleeping stack.
	wBP.AddBody(NewDynamicBody(unitBox, Vec3{X: 5, Y: 4, Z: 0}, 2))
	wBF.AddBody(NewDynamicBody(unitBox, Vec3{X: 5, Y: 4, Z: 0}, 2))
	for range 45 {
		wBP.Step(dt)
		wBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "wake_by_striker", wBP, wBF)

	// Move the static floor slightly to wake remaining sleepers.
	floorBP.Pos.Y += 0.05
	floorBF.Pos.Y += 0.05
	for range 20 {
		wBP.Step(dt)
		wBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "wake_by_static_move", wBP, wBF)
}

func TestWorld3DSleepingBroadphaseMutationsParity(t *testing.T) {
	const dt = time.Second / 60
	unitBox := BoxShape(Box{HalfExtents: Vec3{X: 0.5, Y: 0.5, Z: 0.5}})

	// 1. Static shape shrink + SyncBroadphase() before Step must not carry stale contacts.
	buildShrink := func(bruteForce bool) (*World, *Body) {
		w := NewWorld()
		w.bp.bruteForce = bruteForce
		floor := w.AddBody(NewStaticBody(BoxShape(Box{HalfExtents: Vec3{X: 10, Y: 0.5, Z: 10}}), Vec3{Y: -0.5}))
		w.AddBody(NewDynamicBody(unitBox, Vec3{X: 4, Y: 0.5, Z: 0}, 1))
		return w, floor
	}
	wBP, floorBP := buildShrink(false)
	wBF, floorBF := buildShrink(true)
	for range 120 {
		wBP.Step(dt)
		wBF.Step(dt)
	}
	floorBP.Shape = BoxShape(Box{HalfExtents: Vec3{X: 1, Y: 0.5, Z: 1}})
	floorBF.Shape = BoxShape(Box{HalfExtents: Vec3{X: 1, Y: 0.5, Z: 1}})
	wBP.SyncBroadphase()
	wBF.SyncBroadphase()
	for range 10 {
		wBP.Step(dt)
		wBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "static_shrink_after_sync", wBP, wBF)

	// 2. Sleeping body with a compound trigger child must keep trigger overlap parity.
	buildCompound := func(bruteForce bool) *World {
		w := NewWorld()
		w.bp.bruteForce = bruteForce
		w.AddBody(NewStaticBody(BoxShape(Box{HalfExtents: Vec3{X: 10, Y: 0.5, Z: 10}}), Vec3{Y: -0.5}))
		comp := CompoundShape(
			CompoundChild{Shape: unitBox},
			CompoundChild{Shape: SphereShape(Sphere{Radius: 0.8}), Trigger: true},
		)
		w.AddBody(NewDynamicBody(comp, Vec3{Y: 0.5}, 1))
		return w
	}
	cBP := buildCompound(false)
	cBF := buildCompound(true)
	for range 140 {
		cBP.Step(dt)
		cBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "compound_trigger_child_sleep", cBP, cBF)

	// 3. Layer/Mask and IgnoreCollision/AllowCollision mutations while sleeping.
	buildMasks := func(bruteForce bool) (*World, *Body, *Body) {
		w := NewWorld()
		w.bp.bruteForce = bruteForce
		w.AddBody(NewStaticBody(BoxShape(Box{HalfExtents: Vec3{X: 10, Y: 0.5, Z: 10}}), Vec3{Y: -0.5}))
		box := w.AddBody(NewDynamicBody(unitBox, Vec3{Y: 0.5}, 1))
		wall := w.AddBody(NewStaticBody(unitBox, Vec3{X: 0.2, Y: 0.5, Z: 0}))
		wall.Mask = 0
		w.IgnoreCollision(box, wall)
		return w, box, wall
	}
	mBP, boxBP, wallBP := buildMasks(false)
	mBF, boxBF, wallBF := buildMasks(true)
	for range 120 {
		mBP.Step(dt)
		mBF.Step(dt)
	}
	wallBP.Mask = LayerAll
	wallBF.Mask = LayerAll
	mBP.AllowCollision(boxBP, wallBP)
	mBF.AllowCollision(boxBF, wallBF)
	for range 10 {
		mBP.Step(dt)
		mBF.Step(dt)
	}
	assertWorlds3DBitIdentical(t, "mask_and_allow_collision_sleep", mBP, mBF)
}
