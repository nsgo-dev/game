package anim3d_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// buildHumanoidTestDoc constructs a skinned glTF 2.0 character rig suitable for
// LookAt, TwoBoneIK, ChainIK (with limits), and FootPlacement tests:
//
//	0: MeshNode (non-skin mesh node)
//	1: Hips        at (0, 1.0, 0)
//	2: Spine       parent Hips       at (0, 0.2, 0)
//	3: Chest       parent Spine      at (0, 0.3, 0)
//	4: Head        parent Chest      at (0, 0.25, 0)
//	5: UpperArm.R  parent Chest      at (0.2, 0.15, 0)
//	6: Forearm.R   parent UpperArm.R at (0.35, 0, 0)
//	7: Hand.R      parent Forearm.R  at (0.35, 0, 0)
//	8: UpperLeg.L  parent Hips       at (-0.15, 0, 0)
//	9: LowerLeg.L  parent UpperLeg.L at (0, -0.5, 0)
//	10: Foot.L     parent LowerLeg.L at (0, -0.5, 0)
//	11: Knee.L     parent Hips       at (-0.15, -0.5, -0.6)  (pole bone in front of knee, -Z forward)
//	12: UpperLeg.R parent Hips       at (0.15, 0, 0)
//	13: LowerLeg.R parent UpperLeg.R at (0, -0.5, 0)
//	14: Foot.R     parent LowerLeg.R at (0, -0.5, 0)
//	15: Knee.R     parent Hips       at (0.15, -0.5, -0.6)
func buildHumanoidTestDoc() *gltf.Document {
	id := math3d.QuatIdentity()
	one := math3d.Vec3One()
	nodes := []gltf.Node{
		{Name: "MeshNode", Parent: -1, Mesh: 0, Skin: 0, Rotation: id, Scale: one},
		{Name: "Hips", Parent: -1, Children: []int{2, 8, 11, 12, 15}, Translation: math3d.Vec3{Y: 1.0}, Rotation: id, Scale: one},
		{Name: "Spine", Parent: 1, Children: []int{3}, Translation: math3d.Vec3{Y: 0.2}, Rotation: id, Scale: one},
		{Name: "Chest", Parent: 2, Children: []int{4, 5}, Translation: math3d.Vec3{Y: 0.3}, Rotation: id, Scale: one},
		{Name: "Head", Parent: 3, Translation: math3d.Vec3{Y: 0.25}, Rotation: id, Scale: one},
		{Name: "UpperArm.R", Parent: 3, Children: []int{6}, Translation: math3d.Vec3{X: 0.2, Y: 0.15}, Rotation: id, Scale: one},
		{Name: "Forearm.R", Parent: 5, Children: []int{7}, Translation: math3d.Vec3{X: 0.35}, Rotation: id, Scale: one},
		{Name: "Hand.R", Parent: 6, Translation: math3d.Vec3{X: 0.35}, Rotation: id, Scale: one},
		{Name: "UpperLeg.L", Parent: 1, Children: []int{9}, Translation: math3d.Vec3{X: -0.15}, Rotation: id, Scale: one},
		{Name: "LowerLeg.L", Parent: 8, Children: []int{10}, Translation: math3d.Vec3{Y: -0.5}, Rotation: id, Scale: one},
		{Name: "Foot.L", Parent: 9, Translation: math3d.Vec3{Y: -0.5}, Rotation: id, Scale: one},
		{Name: "Knee.L", Parent: 1, Translation: math3d.Vec3{X: -0.15, Y: -0.5, Z: -0.6}, Rotation: id, Scale: one},
		{Name: "UpperLeg.R", Parent: 1, Children: []int{13}, Translation: math3d.Vec3{X: 0.15}, Rotation: id, Scale: one},
		{Name: "LowerLeg.R", Parent: 12, Children: []int{14}, Translation: math3d.Vec3{Y: -0.5}, Rotation: id, Scale: one},
		{Name: "Foot.R", Parent: 13, Translation: math3d.Vec3{Y: -0.5}, Rotation: id, Scale: one},
		{Name: "Knee.R", Parent: 1, Translation: math3d.Vec3{X: 0.15, Y: -0.5, Z: -0.6}, Rotation: id, Scale: one},
	}
	return &gltf.Document{
		Nodes: nodes,
		Skins: []gltf.Skin{
			{
				Name:     "CharacterSkin",
				Skeleton: 1,
				Joints:   []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
			},
		},
	}
}

// evalWorldTransforms computes exact world Mat4 and Quat per joint in rig order
// so tests independently verify solver output.
func evalWorldTransforms(rig *anim3d.Rig, pose anim3d.Pose, modelWorld math3d.Mat4) ([]math3d.Mat4, []math3d.Quat) {
	n := rig.JointCount()
	mats := make([]math3d.Mat4, n)
	rots := make([]math3d.Quat, n)
	done := make([]bool, n)

	var modelRot math3d.Quat
	if _, r, _, ok := modelWorld.Decompose(); ok {
		modelRot = r.Norm()
	} else {
		modelRot = math3d.QuatIdentity()
	}

	var eval func(int)
	eval = func(i int) {
		if done[i] {
			return
		}
		tr := rig.RestTransform(i)
		if i < len(pose.Joints) {
			tr = pose.Joints[i]
		}
		p := rig.Parent(i)
		if p < 0 {
			mats[i] = modelWorld.Mul(tr.ToMat4())
			rots[i] = modelRot.Mul(tr.Rot.Norm()).Norm()
		} else {
			eval(p)
			mats[i] = mats[p].Mul(tr.ToMat4())
			rots[i] = rots[p].Mul(tr.Rot.Norm()).Norm()
		}
		done[i] = true
	}
	for i := range n {
		eval(i)
	}
	return mats, rots
}

func worldPosOf(mats []math3d.Mat4, idx int) math3d.Vec3 {
	m := mats[idx]
	return math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}
}

func quatAngleBetween(a, b math3d.Quat) float32 {
	rel := a.Inverse().Mul(b).Norm()
	if rel.W < 0 {
		rel = math3d.Quat{X: -rel.X, Y: -rel.Y, Z: -rel.Z, W: -rel.W}
	}
	v := math3d.Vec3{X: rel.X, Y: rel.Y, Z: rel.Z}
	return 2 * float32(math.Atan2(float64(v.Len()), float64(rel.W)))
}

func TestRigValidation(t *testing.T) {
	if _, err := anim3d.NewRig(nil, 0); err == nil {
		t.Fatal("NewRig(nil, 0) succeeded, want error")
	}
	doc := buildHumanoidTestDoc()
	if _, err := anim3d.NewRig(doc, -1); err == nil {
		t.Fatal("NewRig(doc, -1) succeeded, want error")
	}
	if _, err := anim3d.NewRig(doc, 1); err == nil {
		t.Fatal("NewRig(doc, 1) succeeded, want error")
	}

	rig, err := anim3d.NewRig(doc, 0)
	if err != nil {
		t.Fatalf("NewRig: %v", err)
	}
	if rig.JointCount() != len(doc.Nodes) {
		t.Fatalf("JointCount = %d, want %d", rig.JointCount(), len(doc.Nodes))
	}
	if _, ok := rig.BoneIndex("MeshNode"); ok {
		t.Fatal("non-skin MeshNode should not be registered in skinned Rig")
	}
	headIdx, ok := rig.BoneIndex("Head")
	if !ok || headIdx != 4 {
		t.Fatalf("BoneIndex(Head) = (%d, %v), want (4, true)", headIdx, ok)
	}
	chain, ok := rig.Chain("Spine", "Hand.R")
	if !ok || len(chain) != 5 {
		t.Fatalf("Chain(Spine, Hand.R) = (%v, %v), want len 5", chain, ok)
	}
	if _, ok := rig.Chain("Hand.R", "Spine"); ok {
		t.Fatal("reversed chain should fail")
	}

	// NewRigFromBones validation.
	if _, err := anim3d.NewRigFromBones([]anim3d.BoneDesc{{Name: "A", Parent: 0}}); err == nil {
		t.Fatal("self-parent cycle succeeded, want error")
	}
	if _, err := anim3d.NewRigFromBones([]anim3d.BoneDesc{{Name: "A", Parent: 1}, {Name: "B", Parent: 0}}); err == nil {
		t.Fatal("two-node cycle succeeded, want error")
	}
	if _, err := anim3d.NewRigFromBones([]anim3d.BoneDesc{{Name: "A", Parent: 5}}); err == nil {
		t.Fatal("out-of-range parent succeeded, want error")
	}
}

func TestModifierStackInfluence(t *testing.T) {
	rig, err := anim3d.NewRigFromBones([]anim3d.BoneDesc{
		{Name: "Root", Parent: -1, Rest: math3d.TransformIdentity()},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := anim3d.NewPose(1)
	s := anim3d.NewModifierStack(rig, anim3d.PoseModifierFunc(func(p *anim3d.Pose, _ *anim3d.ModifierContext) {
		p.Joints[0].Pos.X = 4
	}))

	s.SetInfluence(0, 0)
	if got := s.Apply(p, math3d.Mat4Identity()).Joints[0].Pos.X; got != 0 {
		t.Fatalf("zero influence applied: got X = %v, want 0", got)
	}
	s.SetInfluence(0, float32(math.NaN()))
	if got := s.Apply(p, math3d.Mat4Identity()).Joints[0].Pos.X; got != 0 {
		t.Fatalf("NaN influence applied: got X = %v, want 0", got)
	}
	s.SetInfluence(0, 1)
	if got := s.Apply(p, math3d.Mat4Identity()).Joints[0].Pos.X; got != 4 {
		t.Fatalf("full influence gave X = %v, want 4", got)
	}
	s.SetInfluence(0, 0.25)
	if got := s.Apply(p, math3d.Mat4Identity()).Joints[0].Pos.X; got != 1 {
		t.Fatalf("influence 0.25 gave X = %v, want 1", got)
	}
	if p.Joints[0].Pos.X != 0 {
		t.Fatal("Apply mutated its input pose")
	}

	// Influence 0 across a full humanoid modifier stack returns exact input pose.
	doc := buildHumanoidTestDoc()
	hRig, err := anim3d.NewRig(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	base := hRig.RestPose()
	full := anim3d.NewModifierStack(hRig,
		&anim3d.LookAt{Bone: "Head", Forward: math3d.Vec3Forward(), MaxYaw: 1.2, MaxPitch: 0.6},
		&anim3d.TwoBoneIK{Root: "UpperLeg.L", Mid: "LowerLeg.L", Tip: "Foot.L", PoleBone: "Knee.L"},
		&anim3d.ChainIK{Root: "Spine", Tip: "Hand.R", Solver: anim3d.CCD},
	)
	full.SetTarget("Head", math3d.Vec3{X: 3, Y: 2, Z: -2})
	full.SetTarget("Foot.L", math3d.Vec3{X: -0.15, Y: 0.2, Z: -0.2})
	full.SetTarget("Hand.R", math3d.Vec3{X: 0.5, Y: 1.8, Z: -0.4})
	for i := range 3 {
		full.SetInfluence(i, 0)
	}
	got := full.Apply(base, math3d.Mat4Identity())
	for i := range base.Joints {
		if got.Joints[i] != base.Joints[i] {
			t.Fatalf("joint %d changed at influence 0: got %+v, want %+v", i, got.Joints[i], base.Joints[i])
		}
	}
}

func TestLookAtLimitsClampYawAndPitch(t *testing.T) {
	doc := buildHumanoidTestDoc()
	rig, err := anim3d.NewRig(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	headIdx, _ := rig.BoneIndex("Head")

	const maxYaw = 0.7
	const maxPitch = 0.4

	stack := anim3d.NewModifierStack(rig, &anim3d.LookAt{
		Bone:     "Head",
		Forward:  math3d.Vec3Forward(),
		MaxYaw:   maxYaw,
		MaxPitch: maxPitch,
	})
	base := rig.RestPose()
	model := math3d.Mat4Identity()
	baseMats, _ := evalWorldTransforms(rig, base, model)
	headPos := worldPosOf(baseMats, headIdx)

	cases := []struct {
		name      string
		offset    math3d.Vec3
		wantYaw   float32
		wantPitch float32
	}{
		{"inside limits", math3d.Vec3{X: 0.3, Y: 0.2, Z: -1.0}, float32(math.Atan2(0.3, 1.0)), float32(math.Atan2(0.2, math.Hypot(0.3, 1.0)))},
		{"clamp +yaw", math3d.Vec3{X: 5.0, Y: 0, Z: 0.5}, maxYaw, 0},
		{"clamp -yaw", math3d.Vec3{X: -5.0, Y: 0, Z: 0.5}, -maxYaw, 0},
		{"clamp +pitch", math3d.Vec3{X: 0, Y: 5.0, Z: -0.2}, 0, maxPitch},
		{"clamp -pitch", math3d.Vec3{X: 0, Y: -5.0, Z: -0.2}, 0, -maxPitch},
		{"clamp both", math3d.Vec3{X: 4.0, Y: 4.0, Z: 1.0}, maxYaw, maxPitch},
		{"directly behind", math3d.Vec3{X: 0, Y: 0, Z: 5.0}, maxYaw, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stack.SetTarget("Head", headPos.Add(tc.offset))
			pose := stack.Apply(base, model)
			_, rots := evalWorldTransforms(rig, pose, model)
			fwd := rots[headIdx].RotateVec3(math3d.Vec3Forward()).Norm()

			gotYaw := float32(math.Atan2(float64(fwd.X), float64(-fwd.Z)))
			gotPitch := float32(math.Atan2(float64(fwd.Y), math.Hypot(float64(fwd.X), float64(-fwd.Z))))

			if math.Abs(float64(gotYaw)) > maxYaw+1e-4 {
				t.Errorf("yaw = %v exceeds MaxYaw %v", gotYaw, maxYaw)
			}
			if math.Abs(float64(gotPitch)) > maxPitch+1e-4 {
				t.Errorf("pitch = %v exceeds MaxPitch %v", gotPitch, maxPitch)
			}
			if !math3d.ApproxEqual(gotYaw, tc.wantYaw, 1e-3) {
				t.Errorf("yaw = %v, want %v", gotYaw, tc.wantYaw)
			}
			if !math3d.ApproxEqual(gotPitch, tc.wantPitch, 1e-3) {
				t.Errorf("pitch = %v, want %v", gotPitch, tc.wantPitch)
			}

			// Verify zero roll/twist introduced: local right axis stays horizontal (Y == 0).
			right := rots[headIdx].RotateVec3(math3d.Vec3Right()).Norm()
			if math.Abs(float64(right.Y)) > 1e-4 {
				t.Errorf("spurious roll introduced: world right.Y = %v, want 0", right.Y)
			}
		})
	}

	// Smoothing determinism and convergence across fixed steps.
	s1 := anim3d.NewModifierStack(rig, &anim3d.LookAt{Bone: "Head", Forward: math3d.Vec3Forward(), MaxYaw: 1.2, MaxPitch: 0.6, Smooth: 8})
	s2 := anim3d.NewModifierStack(rig, &anim3d.LookAt{Bone: "Head", Forward: math3d.Vec3Forward(), MaxYaw: 1.2, MaxPitch: 0.6, Smooth: 8})
	target := headPos.Add(math3d.Vec3{X: 1, Y: 0.2, Z: -1})
	s1.SetTarget("Head", target)
	s2.SetTarget("Head", target)
	s1.SetStepDuration(time.Second / 60)
	s2.SetStepDuration(time.Second / 60)

	var p1, p2 anim3d.Pose
	first := s1.Apply(base, model).Clone()
	_ = s2.Apply(base, model)
	for range 120 {
		p1 = s1.Apply(base, model)
		p2 = s2.Apply(base, model)
	}
	if p1.Joints[headIdx] != p2.Joints[headIdx] {
		t.Fatalf("non-deterministic smoothed LookAt: %+v vs %+v", p1.Joints[headIdx], p2.Joints[headIdx])
	}
	if first.Joints[headIdx].Rot.ApproxEqual(p1.Joints[headIdx].Rot, 1e-2) {
		t.Fatal("smoothed LookAt did not advance over time")
	}
	_, rots := evalWorldTransforms(rig, p1, model)
	gotFwd := rots[headIdx].RotateVec3(math3d.Vec3Forward()).Norm()
	wantFwd := target.Sub(headPos).Norm()
	if !gotFwd.ApproxEqual(wantFwd, 1e-3) {
		t.Fatalf("smoothed LookAt failed to converge: got %v, want %v", gotFwd, wantFwd)
	}
}

func TestTwoBoneIKOnGLTFTestRig(t *testing.T) {
	doc := buildHumanoidTestDoc()
	rig, err := anim3d.NewRig(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	upperIdx, _ := rig.BoneIndex("UpperLeg.L")
	lowerIdx, _ := rig.BoneIndex("LowerLeg.L")
	footIdx, _ := rig.BoneIndex("Foot.L")

	stack := anim3d.NewModifierStack(rig, &anim3d.TwoBoneIK{
		Root:     "UpperLeg.L",
		Mid:      "LowerLeg.L",
		Tip:      "Foot.L",
		PoleBone: "Knee.L",
	})

	// Test under a translated and Y-rotated modelWorld to prove local/world conversion works.
	model := math3d.Translate(math3d.Vec3{X: 3, Y: 0.5, Z: -2}).Mul(math3d.RotateY(0.6))
	base := rig.RestPose()

	// Add initial axial twist around UpperLeg.L's bone axis (+Y/-Y) to verify twist preservation.
	base.Joints[upperIdx].Rot = math3d.QuatFromAxisAngle(math3d.Vec3Up(), 0.35)

	baseMats, _ := evalWorldTransforms(rig, base, model)
	hipPos := worldPosOf(baseMats, upperIdx)
	// Place a reachable foot target slightly raised and forward in character space.
	localTarget := math3d.Vec3{X: -0.15, Y: 0.25, Z: -0.25}
	targetWorld := model.TransformPoint(localTarget)
	if hipPos.Dist(targetWorld) >= 1.0 {
		t.Fatalf("test setup error: target %v not strictly inside reach from hip %v", targetWorld, hipPos)
	}

	stack.SetTarget("Foot.L", targetWorld)
	solved := stack.Apply(base, model)

	mats, _ := evalWorldTransforms(rig, solved, model)
	gotHip := worldPosOf(mats, upperIdx)
	gotKnee := worldPosOf(mats, lowerIdx)
	gotFoot := worldPosOf(mats, footIdx)

	if dist := gotFoot.Dist(targetWorld); dist > 1e-3 {
		t.Fatalf("Foot.L missed target: got %v, want %v (err=%v)", gotFoot, targetWorld, dist)
	}
	if !math3d.ApproxEqual(gotHip.Dist(gotKnee), 0.5, 1e-4) {
		t.Fatalf("upper leg length changed: %v", gotHip.Dist(gotKnee))
	}
	if !math3d.ApproxEqual(gotKnee.Dist(gotFoot), 0.5, 1e-4) {
		t.Fatalf("lower leg length changed: %v", gotKnee.Dist(gotFoot))
	}

	// Knee should bend toward Knee.L (character -Z forward direction).
	charFwd := model.TransformDir(math3d.Vec3Forward()).Norm()
	midChord := gotHip.Add(gotFoot).Scale(0.5)
	if gotKnee.Sub(midChord).Dot(charFwd) <= 0 {
		t.Fatalf("knee bent away from PoleBone Knee.L: knee=%v midChord=%v fwd=%v", gotKnee, midChord, charFwd)
	}

	// Unreachable target clamps cleanly without NaN and stretches along hip->target.
	farTarget := hipPos.Add(math3d.Vec3{X: 0, Y: -5, Z: -5})
	stack.SetTarget("Foot.L", farTarget)
	stretched := stack.Apply(base, model)
	for i, j := range stretched.Joints {
		if !j.Pos.IsFinite() || !j.Scale.IsFinite() {
			t.Fatalf("joint %d non-finite on unreachable target: %+v", i, j)
		}
	}
	farMats, _ := evalWorldTransforms(rig, stretched, model)
	gotFarFoot := worldPosOf(farMats, footIdx)
	wantDir := farTarget.Sub(hipPos).Norm()
	gotDir := gotFarFoot.Sub(hipPos).Norm()
	if !gotDir.ApproxEqual(wantDir, 1e-3) {
		t.Fatalf("unreachable target dir = %v, want %v", gotDir, wantDir)
	}
}

func TestSolveCCD(t *testing.T) {
	joints := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 2, Y: 0, Z: 0},
		{X: 3, Y: 0, Z: 0},
	}
	target := math3d.Vec3{X: 1.2, Y: 1.5, Z: 0.4}
	solved := anim3d.SolveCCD(joints, target, 60, 1e-4)
	if len(solved) != len(joints) {
		t.Fatalf("len = %d, want %d", len(solved), len(joints))
	}
	if !solved[0].ApproxEqual(joints[0], 1e-5) {
		t.Fatalf("root moved: %v", solved[0])
	}
	if d := solved[len(solved)-1].Dist(target); d > 1e-3 {
		t.Fatalf("CCD missed target: dist=%v, end=%v, target=%v", d, solved[len(solved)-1], target)
	}
	for i := range len(solved) - 1 {
		if l := solved[i+1].Dist(solved[i]); !math3d.ApproxEqual(l, 1.0, 1e-4) {
			t.Fatalf("segment %d length = %v, want 1", i, l)
		}
	}

	// Collinear target inside reach still converges.
	collinear := anim3d.SolveCCD(joints, math3d.Vec3{X: 1.0, Y: 0, Z: 0}, 30, 1e-3)
	if d := collinear[len(collinear)-1].Dist(math3d.Vec3{X: 1, Y: 0, Z: 0}); d > 1e-2 {
		t.Fatalf("collinear CCD missed target: dist=%v", d)
	}

	// Edge cases: empty, single, NaN.
	if got := anim3d.SolveCCD(nil, target, 10, 1e-4); got != nil {
		t.Fatalf("empty SolveCCD = %v, want nil", got)
	}
	nanTarget := math3d.Vec3{X: float32(math.NaN())}
	gotNaN := anim3d.SolveCCD(joints, nanTarget, 10, 1e-4)
	for i := range joints {
		if gotNaN[i] != joints[i] {
			t.Fatalf("NaN target mutated joint %d", i)
		}
	}
}

func TestChainIKCCDWithJointLimits(t *testing.T) {
	doc := buildHumanoidTestDoc()
	rig, err := anim3d.NewRig(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	forearmIdx, _ := rig.BoneIndex("Forearm.R")
	upperArmIdx, _ := rig.BoneIndex("UpperArm.R")
	handIdx, _ := rig.BoneIndex("Hand.R")

	// 1. Cone/swing angle limit without explicit Axis (matches issue #1406 proposal).
	const minA = 0.0
	const maxA = 0.8
	stack := anim3d.NewModifierStack(rig, &anim3d.ChainIK{
		Root:       "Spine",
		Tip:        "Hand.R",
		Solver:     anim3d.CCD,
		Iterations: 20,
		Tolerance:  1e-4,
		Limits: []anim3d.JointLimit{
			{Bone: "Forearm.R", MinAngle: minA, MaxAngle: maxA},
			{Bone: "UpperArm.R", MinAngle: 0, MaxAngle: 1.0},
		},
	})

	base := rig.RestPose()
	model := math3d.Mat4Identity()
	targets := []math3d.Vec3{
		{X: 0.4, Y: 1.9, Z: -0.3},
		{X: -0.6, Y: 1.0, Z: 0.6},
		{X: 0.2, Y: 0.3, Z: -0.8},
		{X: 0.0, Y: 2.5, Z: 0.0},
		{X: 1.5, Y: 1.6, Z: 0.5},
	}

	for _, target := range targets {
		stack.SetTarget("Hand.R", target)
		solved := stack.Apply(base, model)

		forearmAngle := quatAngleBetween(rig.RestTransform(forearmIdx).Rot, solved.Joints[forearmIdx].Rot)
		if forearmAngle > maxA+1e-4 {
			t.Errorf("target %v: Forearm.R angle = %v exceeds MaxAngle %v", target, forearmAngle, maxA)
		}
		upperAngle := quatAngleBetween(rig.RestTransform(upperArmIdx).Rot, solved.Joints[upperArmIdx].Rot)
		if upperAngle > 1.0+1e-4 {
			t.Errorf("target %v: UpperArm.R angle = %v exceeds MaxAngle 1.0", target, upperAngle)
		}
	}

	// 2. Explicit hinge-axis limit: Forearm.R bends only around +Z in [0, 1.2].
	hingeStack := anim3d.NewModifierStack(rig, &anim3d.ChainIK{
		Root:       "UpperArm.R",
		Tip:        "Hand.R",
		Solver:     anim3d.CCD,
		Iterations: 25,
		Tolerance:  1e-4,
		Limits: []anim3d.JointLimit{
			{Bone: "Forearm.R", Axis: math3d.Vec3{Z: 1}, MinAngle: 0, MaxAngle: 1.2},
		},
	})
	for _, target := range targets {
		hingeStack.SetTarget("Hand.R", target)
		solved := hingeStack.Apply(base, model)
		rel := rig.RestTransform(forearmIdx).Rot.Inverse().Mul(solved.Joints[forearmIdx].Rot).Norm()
		if rel.W < 0 {
			rel = math3d.Quat{X: -rel.X, Y: -rel.Y, Z: -rel.Z, W: -rel.W}
		}
		// Must be a pure Z rotation (X and Y imaginary parts ~ 0) with signed angle in [0, 1.2].
		if math.Abs(float64(rel.X)) > 1e-4 || math.Abs(float64(rel.Y)) > 1e-4 {
			t.Errorf("hinge limit leaked off-axis rotation: rel=%+v", rel)
		}
		signedAngle := 2 * float32(math.Atan2(float64(rel.Z), float64(rel.W)))
		if signedAngle < -1e-4 || signedAngle > 1.2+1e-4 {
			t.Errorf("target %v: hinge angle = %v outside [0, 1.2]", target, signedAngle)
		}
	}

	// 3. FABRIK solver mode reaches a reachable target accurately.
	fabrikStack := anim3d.NewModifierStack(rig, &anim3d.ChainIK{
		Root:       "Spine",
		Tip:        "Hand.R",
		Solver:     anim3d.FABRIK,
		Iterations: 20,
		Tolerance:  1e-4,
	})
	reachTarget := math3d.Vec3{X: 0.65, Y: 1.85, Z: -0.25}
	fabrikStack.SetTarget("Hand.R", reachTarget)
	fabPose := fabrikStack.Apply(base, model)
	fabMats, _ := evalWorldTransforms(rig, fabPose, model)
	if d := worldPosOf(fabMats, handIdx).Dist(reachTarget); d > 1e-2 {
		t.Fatalf("ChainIK FABRIK missed reachable target: dist=%v", d)
	}
}

func TestFootPlacement(t *testing.T) {
	doc := buildHumanoidTestDoc()
	rig, err := anim3d.NewRig(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	hipsIdx, _ := rig.BoneIndex("Hips")
	footLIdx, _ := rig.BoneIndex("Foot.L")
	footRIdx, _ := rig.BoneIndex("Foot.R")

	// Case 1: Stairs — left foot on a +0.25 step, right foot on a -0.20 drop.
	// Pelvis should lower by -0.20 so Foot.R reaches without stretching, while
	// Foot.L bends its knee to sit on the +0.25 step and both feet stay level.
	stairRay := func(from, to math3d.Vec3) (math3d.Vec3, math3d.Vec3, bool) {
		if from.X < 0 {
			return math3d.Vec3{X: from.X, Y: 0.25, Z: from.Z}, math3d.Vec3Up(), true
		}
		return math3d.Vec3{X: from.X, Y: -0.20, Z: from.Z}, math3d.Vec3Up(), true
	}

	fp := &anim3d.FootPlacement{
		Pelvis: "Hips",
		Feet: []anim3d.FootConfig{
			{Foot: "Foot.L", PoleBone: "Knee.L"},
			{Foot: "Foot.R", PoleBone: "Knee.R"},
		},
		Ray:             stairRay,
		RayUp:           0.6,
		RayDown:         0.6,
		MaxPelvisOffset: 0.5,
	}
	stack := anim3d.NewModifierStack(rig, fp)
	base := rig.RestPose()
	solved := stack.Apply(base, math3d.Mat4Identity())

	mats, rots := evalWorldTransforms(rig, solved, math3d.Mat4Identity())
	if !math3d.ApproxEqual(worldPosOf(mats, hipsIdx).Y, 0.80, 1e-3) {
		t.Fatalf("pelvis Y = %v, want 0.80 (lowered by -0.20)", worldPosOf(mats, hipsIdx).Y)
	}
	if !math3d.ApproxEqual(worldPosOf(mats, footLIdx).Y, 0.25, 1e-2) {
		t.Fatalf("Foot.L Y = %v, want 0.25", worldPosOf(mats, footLIdx).Y)
	}
	if !math3d.ApproxEqual(worldPosOf(mats, footRIdx).Y, -0.20, 1e-2) {
		t.Fatalf("Foot.R Y = %v, want -0.20", worldPosOf(mats, footRIdx).Y)
	}
	// Both feet stay level with flat stair surfaces even though Foot.L's knee bent.
	if upL := rots[footLIdx].RotateVec3(math3d.Vec3Up()).Norm(); !upL.ApproxEqual(math3d.Vec3Up(), 1e-3) {
		t.Fatalf("Foot.L world up = %v, want (0,1,0)", upL)
	}

	// Case 2: Single-foot proposal form on a 25-degree sloped surface raised by +0.15.
	slopeNormal := math3d.Vec3{X: 0, Y: float32(math.Cos(0.4)), Z: float32(math.Sin(0.4))}.Norm()
	single := anim3d.NewModifierStack(rig, &anim3d.FootPlacement{
		Foot: "Foot.L",
		Ray: func(from, to math3d.Vec3) (math3d.Vec3, math3d.Vec3, bool) {
			return math3d.Vec3{X: from.X, Y: 0.15, Z: from.Z}, slopeNormal, true
		},
	})
	sloped := single.Apply(base, math3d.Mat4Identity())
	sMats, sRots := evalWorldTransforms(rig, sloped, math3d.Mat4Identity())
	if !math3d.ApproxEqual(worldPosOf(sMats, hipsIdx).Y, 1.15, 1e-3) {
		t.Fatalf("raised pelvis Y = %v, want 1.15", worldPosOf(sMats, hipsIdx).Y)
	}
	if gotUp := sRots[footLIdx].RotateVec3(math3d.Vec3Up()).Norm(); !gotUp.ApproxEqual(slopeNormal, 1e-3) {
		t.Fatalf("sloped Foot.L up = %v, want %v", gotUp, slopeNormal)
	}

	// Case 3: Ray miss leaves pose unchanged.
	missStack := anim3d.NewModifierStack(rig, &anim3d.FootPlacement{
		Foot: "Foot.L",
		Ray: func(from, to math3d.Vec3) (math3d.Vec3, math3d.Vec3, bool) {
			return math3d.Vec3{}, math3d.Vec3{}, false
		},
	})
	missed := missStack.Apply(base, math3d.Mat4Identity())
	for i := range base.Joints {
		if missed.Joints[i] != base.Joints[i] {
			t.Fatalf("ray miss changed joint %d", i)
		}
	}
}

// build60BoneBenchRig builds a 60-bone humanoid + finger/tail rig for the
// zero-allocation test and benchmark.
func build60BoneBenchRig(tb testing.TB) *anim3d.Rig {
	tb.Helper()
	id := math3d.QuatIdentity()
	one := math3d.Vec3One()
	mk := func(name string, parent int, pos math3d.Vec3) anim3d.BoneDesc {
		return anim3d.BoneDesc{
			Name:   name,
			Parent: parent,
			Rest:   math3d.Transform{Pos: pos, Rot: id, Scale: one},
		}
	}
	bones := []anim3d.BoneDesc{
		mk("Hips", -1, math3d.Vec3{Y: 1.0}),
		mk("Spine", 0, math3d.Vec3{Y: 0.2}),
		mk("Chest", 1, math3d.Vec3{Y: 0.3}),
		mk("Neck", 2, math3d.Vec3{Y: 0.15}),
		mk("Head", 3, math3d.Vec3{Y: 0.15}),
		mk("UpperArm.R", 2, math3d.Vec3{X: 0.2, Y: 0.1}),
		mk("Forearm.R", 5, math3d.Vec3{X: 0.35}),
		mk("Hand.R", 6, math3d.Vec3{X: 0.35}),
		mk("UpperLeg.L", 0, math3d.Vec3{X: -0.15}),
		mk("LowerLeg.L", 8, math3d.Vec3{Y: -0.5}),
		mk("Foot.L", 9, math3d.Vec3{Y: -0.5}),
		mk("Knee.L", 0, math3d.Vec3{X: -0.15, Y: -0.5, Z: -0.6}),
		mk("UpperLeg.R", 0, math3d.Vec3{X: 0.15}),
		mk("LowerLeg.R", 12, math3d.Vec3{Y: -0.5}),
		mk("Foot.R", 13, math3d.Vec3{Y: -0.5}),
		mk("Knee.R", 0, math3d.Vec3{X: 0.15, Y: -0.5, Z: -0.6}),
	}
	// Pad to 60 bones with fingers, left arm, and cape/tail chains.
	parent := 2
	for len(bones) < 60 {
		idx := len(bones)
		bones = append(bones, mk(fmt.Sprintf("Extra_%02d", idx), parent, math3d.Vec3{Y: 0.05}))
		if idx%4 == 0 {
			parent = 2
		} else {
			parent = idx
		}
	}
	rig, err := anim3d.NewRigFromBones(bones)
	if err != nil {
		tb.Fatalf("NewRigFromBones: %v", err)
	}
	return rig
}

func new4ModifierBenchStack(tb testing.TB) (*anim3d.Rig, *anim3d.ModifierStack, anim3d.Pose) {
	tb.Helper()
	rig := build60BoneBenchRig(tb)
	flatRay := func(from, to math3d.Vec3) (math3d.Vec3, math3d.Vec3, bool) {
		return math3d.Vec3{X: from.X, Y: 0.05, Z: from.Z}, math3d.Vec3Up(), true
	}
	stack := anim3d.NewModifierStack(rig,
		&anim3d.FootPlacement{
			Pelvis: "Hips",
			Feet: []anim3d.FootConfig{
				{Foot: "Foot.L", PoleBone: "Knee.L"},
				{Foot: "Foot.R", PoleBone: "Knee.R"},
			},
			Ray: flatRay,
		},
		&anim3d.LookAt{Bone: "Head", Forward: math3d.Vec3Forward(), MaxYaw: 1.2, MaxPitch: 0.6, Smooth: 8},
		&anim3d.TwoBoneIK{Root: "UpperLeg.L", Mid: "LowerLeg.L", Tip: "Foot.L", PoleBone: "Knee.L"},
		&anim3d.ChainIK{
			Root:       "Spine",
			Tip:        "Hand.R",
			Solver:     anim3d.CCD,
			Iterations: 8,
			Tolerance:  1e-3,
			Limits:     []anim3d.JointLimit{{Bone: "Forearm.R", MinAngle: 0, MaxAngle: 2.6}},
		},
	)
	stack.SetTarget("Head", math3d.Vec3{X: 1.2, Y: 1.8, Z: -2.0})
	stack.SetTarget("Foot.L", math3d.Vec3{X: -0.15, Y: 0.1, Z: -0.1})
	stack.SetTarget("Hand.R", math3d.Vec3{X: 0.6, Y: 1.7, Z: -0.3})
	stack.SetInfluence(2, 0.5)
	return rig, stack, rig.RestPose()
}

func TestModifierStackZeroAllocs(t *testing.T) {
	_, stack, pose := new4ModifierBenchStack(t)
	model := math3d.Mat4Identity()
	// Warm up once before measuring.
	_ = stack.Apply(pose, model)

	allocs := testing.AllocsPerRun(50, func() {
		_ = stack.Apply(pose, model)
	})
	if allocs != 0 {
		t.Fatalf("ModifierStack.Apply allocated %v times/run, want 0", allocs)
	}
}

func BenchmarkModifierStack4Modifiers60Bones(b *testing.B) {
	_, stack, pose := new4ModifierBenchStack(b)
	model := math3d.Mat4Identity()
	_ = stack.Apply(pose, model)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = stack.Apply(pose, model)
	}
}
