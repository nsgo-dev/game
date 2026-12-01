package anim3d_test

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// Compile-time checks that all new nodes satisfy anim3d.PoseSampler.
var (
	_ anim3d.PoseSampler = (*anim3d.OneShot)(nil)
	_ anim3d.PoseSampler = (*anim3d.TimeScale)(nil)
	_ anim3d.PoseSampler = (*anim3d.TimeSeek)(nil)
	_ anim3d.PoseSampler = (*anim3d.AddNode)(nil)
	_ anim3d.PoseSampler = (*anim3d.BlendNode)(nil)
)

func makeConstClip(name string, dur time.Duration, jointCount int, jointIdx int, x float32, loop bool) *anim3d.Clip {
	return &anim3d.Clip{
		Name:       name,
		Duration:   dur,
		Loop:       loop,
		JointCount: jointCount,
		Tracks: []anim3d.JointTrack{
			{
				JointIndex: jointIdx,
				Translations: []anim3d.Vec3Keyframe{
					{Time: 0, Value: math3d.Vec3{X: x}},
					{Time: dur, Value: math3d.Vec3{X: x}},
				},
			},
		},
	}
}

func makeRampClip(name string, dur time.Duration, jointCount int, jointIdx int, fromX, toX float32, loop bool) *anim3d.Clip {
	return &anim3d.Clip{
		Name:       name,
		Duration:   dur,
		Loop:       loop,
		JointCount: jointCount,
		Tracks: []anim3d.JointTrack{
			{
				JointIndex: jointIdx,
				Translations: []anim3d.Vec3Keyframe{
					{Time: 0, Value: math3d.Vec3{X: fromX}},
					{Time: dur, Value: math3d.Vec3{X: toX}},
				},
			},
		},
	}
}

func approxEqual(a, b, tol float32) bool {
	return float32(math.Abs(float64(a-b))) <= tol
}

func TestOneShotFadeAndAutoReturn(t *testing.T) {
	baseClip := makeConstClip("Idle", time.Second, 2, 0, 1, true)
	baseClip.Tracks = append(baseClip.Tracks, anim3d.JointTrack{
		JointIndex: 1,
		Translations: []anim3d.Vec3Keyframe{
			{Time: 0, Value: math3d.Vec3{X: 2}},
			{Time: time.Second, Value: math3d.Vec3{X: 2}},
		},
	})
	slashClip := makeConstClip("Slash", 500*time.Millisecond, 2, 1, 12, false)

	base := anim3d.NewTimeSeek(baseClip)
	mask := anim3d.NewBoneMask(2, 0)
	mask.SetJoint(1, 1)

	os := anim3d.NewOneShot(slashClip, 100*time.Millisecond, 200*time.Millisecond)
	os.Base = base
	os.Mask = mask

	// Before Fire, base pose passes through untouched.
	if os.Active() || os.Weight() != 0 {
		t.Fatalf("before Fire: active=%v weight=%v, want false/0", os.Active(), os.Weight())
	}
	p := os.Update(50 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 1, 1e-4) || !approxEqual(p.Joints[1].Pos.X, 2, 1e-4) {
		t.Fatalf("inactive pose = (%v, %v), want (1, 2)", p.Joints[0].Pos.X, p.Joints[1].Pos.X)
	}

	// Fire: fade-in halfway at 50ms -> weight 0.5 -> joint 1 = lerp(2, 12, 0.5) = 7, joint 0 stays 1.
	os.Fire()
	if !os.Active() {
		t.Fatal("expected Active after Fire")
	}
	p = os.Update(50 * time.Millisecond)
	if !approxEqual(os.Weight(), 0.5, 1e-4) {
		t.Fatalf("fadeIn weight = %v, want 0.5", os.Weight())
	}
	if !approxEqual(p.Joints[0].Pos.X, 1, 1e-4) || !approxEqual(p.Joints[1].Pos.X, 7, 1e-4) {
		t.Fatalf("fadeIn pose = (%v, %v), want (1, 7)", p.Joints[0].Pos.X, p.Joints[1].Pos.X)
	}

	// Hold region at 200ms -> weight 1.0 -> joint 1 = 12, joint 0 stays 1.
	p = os.Update(150 * time.Millisecond)
	if !approxEqual(os.Weight(), 1.0, 1e-4) {
		t.Fatalf("hold weight = %v, want 1.0", os.Weight())
	}
	if !approxEqual(p.Joints[0].Pos.X, 1, 1e-4) || !approxEqual(p.Joints[1].Pos.X, 12, 1e-4) {
		t.Fatalf("hold pose = (%v, %v), want (1, 12)", p.Joints[0].Pos.X, p.Joints[1].Pos.X)
	}

	// Fade-out halfway at 400ms (100ms remaining of 200ms fadeOut) -> weight 0.5 -> joint 1 = 7.
	p = os.Update(200 * time.Millisecond)
	if !approxEqual(os.Weight(), 0.5, 1e-4) {
		t.Fatalf("fadeOut weight = %v, want 0.5", os.Weight())
	}
	if !approxEqual(p.Joints[1].Pos.X, 7, 1e-4) {
		t.Fatalf("fadeOut joint1 = %v, want 7", p.Joints[1].Pos.X)
	}

	// Finish at 500ms -> auto-return to inactive and base pose.
	p = os.Update(100 * time.Millisecond)
	if os.Active() || os.Weight() != 0 {
		t.Fatalf("after completion: active=%v weight=%v, want false/0", os.Active(), os.Weight())
	}
	if !approxEqual(p.Joints[0].Pos.X, 1, 1e-4) || !approxEqual(p.Joints[1].Pos.X, 2, 1e-4) {
		t.Fatalf("post-return pose = (%v, %v), want (1, 2)", p.Joints[0].Pos.X, p.Joints[1].Pos.X)
	}

	// Short clip where FadeIn + FadeOut > Duration still ramps smoothly and auto-returns.
	shortClip := makeConstClip("Quick", 100*time.Millisecond, 2, 1, 12, false)
	shortOS := anim3d.NewOneShot(shortClip, 80*time.Millisecond, 80*time.Millisecond)
	shortOS.Fire()
	shortOS.Update(50 * time.Millisecond)
	if w := shortOS.Weight(); !approxEqual(w, 50.0/80.0, 1e-4) {
		t.Fatalf("short clip mid weight = %v, want %v", w, float32(50.0/80.0))
	}
	shortOS.Update(50 * time.Millisecond)
	if shortOS.Active() || shortOS.Weight() != 0 {
		t.Fatalf("short clip did not auto-return: active=%v weight=%v", shortOS.Active(), shortOS.Weight())
	}

	// Abort stops immediately.
	os.Fire()
	os.Update(50 * time.Millisecond)
	os.Abort()
	if os.Active() || os.Weight() != 0 {
		t.Fatalf("after Abort: active=%v weight=%v, want false/0", os.Active(), os.Weight())
	}
}

func TestTimeScaleNode(t *testing.T) {
	ramp := makeRampClip("Ramp", time.Second, 1, 0, 0, 10, true)

	// Half speed: 400ms wall time advances clip by 200ms -> X = 2.
	half := anim3d.NewTimeScale(anim3d.NewTimeSeek(ramp), 0.5)
	p := half.Update(400 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 2, 1e-4) {
		t.Fatalf("half speed X = %v, want 2", p.Joints[0].Pos.X)
	}

	// Scale 0 pauses playback completely.
	half.SetScale(0)
	p = half.Update(500 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 2, 1e-4) {
		t.Fatalf("paused X = %v, want 2", p.Joints[0].Pos.X)
	}

	// Double speed: 150ms wall time advances clip by 300ms (total 500ms) -> X = 5.
	half.SetScale(2.0)
	p = half.Update(150 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 5, 1e-4) {
		t.Fatalf("double speed X = %v, want 5", p.Joints[0].Pos.X)
	}
}

func TestTimeSeekNode(t *testing.T) {
	ramp := makeRampClip("Ramp", time.Second, 1, 0, 0, 10, false)
	tk := anim3d.NewTimeSeek(ramp)
	tk.Seek(300 * time.Millisecond)
	if p := tk.Pose(); !approxEqual(p.Joints[0].Pos.X, 3, 1e-4) {
		t.Fatalf("seek 300ms X = %v, want 3", p.Joints[0].Pos.X)
	}
	p := tk.Update(200 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 5, 1e-4) {
		t.Fatalf("after +200ms X = %v, want 5", p.Joints[0].Pos.X)
	}
}

func TestAddNodeAndBlendNode(t *testing.T) {
	baseClip := makeConstClip("Idle", time.Second, 2, 0, 3, true)
	recoilClip := makeConstClip("Recoil", time.Second, 2, 0, 7, true)
	refPose := baseClip.Sample(0)

	add := anim3d.NewAddNode(anim3d.NewTimeSeek(baseClip), anim3d.NewTimeSeek(recoilClip), &refPose, 0.5)
	p := add.Update(100 * time.Millisecond)
	// Delta is 7 - 3 = 4; at amount 0.5, result is 3 + 4*0.5 = 5.
	if !approxEqual(p.Joints[0].Pos.X, 5, 1e-4) {
		t.Fatalf("AddNode X = %v, want 5", p.Joints[0].Pos.X)
	}

	bn := anim3d.NewBlendNode(anim3d.NewTimeSeek(baseClip), anim3d.NewTimeSeek(recoilClip), 0.25)
	bp := bn.Update(100 * time.Millisecond)
	// Lerp(3, 7, 0.25) = 4.
	if !approxEqual(bp.Joints[0].Pos.X, 4, 1e-4) {
		t.Fatalf("BlendNode X = %v, want 4", bp.Joints[0].Pos.X)
	}
}

func TestStateMachineTravel(t *testing.T) {
	idle := makeConstClip("Idle", time.Second, 1, 0, 0, true)
	walk := makeConstClip("Walk", time.Second, 1, 0, 5, true)
	run := makeConstClip("Run", time.Second, 1, 0, 10, true)
	crouch := makeConstClip("Crouch", time.Second, 1, 0, -2, true)
	isolated := makeConstClip("Isolated", time.Second, 1, 0, 99, true)

	sm := anim3d.NewStateMachine("idle")
	sm.AddState(anim3d.State{Name: "idle", Clip: idle})
	sm.AddState(anim3d.State{Name: "walk", Clip: walk})
	sm.AddState(anim3d.State{Name: "run", Clip: run})
	sm.AddState(anim3d.State{Name: "crouch", Clip: crouch})
	sm.AddState(anim3d.State{Name: "isolated", Clip: isolated})

	// idle -> walk (100ms) -> run (100ms), plus conflicting walk -> idle condition always true when speed == 0.
	sm.AddTransition(anim3d.Transition{From: "idle", To: "walk", BlendDuration: 100 * time.Millisecond, When: func() bool { return sm.Param("speed") > 1 }})
	sm.AddTransition(anim3d.Transition{From: "walk", To: "idle", BlendDuration: 100 * time.Millisecond, When: func() bool { return sm.Param("speed") <= 1 }})
	sm.AddTransition(anim3d.Transition{From: "walk", To: "run", BlendDuration: 100 * time.Millisecond, When: func() bool { return sm.Param("speed") > 5 }})
	sm.AddTransition(anim3d.Transition{From: "idle", To: "crouch", BlendDuration: 50 * time.Millisecond})

	// Unknown and unreachable states return false without mutating state.
	if sm.Travel("missing") {
		t.Fatal("Travel(missing) = true, want false")
	}
	if sm.Travel("isolated") {
		t.Fatal("Travel(isolated) = true, want false")
	}
	if sm.CurrentState() != "idle" {
		t.Fatalf("CurrentState = %q, want idle", sm.CurrentState())
	}

	// Multi-hop travel: idle -> walk -> run even while speed == 0 (walk -> idle condition must not hijack travel).
	if !sm.Travel("run") {
		t.Fatal("Travel(run) = false, want true")
	}
	if sm.CurrentState() != "walk" || !sm.IsBlending() || sm.TravelTarget() != "run" {
		t.Fatalf("after Travel(run): state=%q blending=%v target=%q", sm.CurrentState(), sm.IsBlending(), sm.TravelTarget())
	}

	// Halfway through hop 1 (idle -> walk): X = 2.5.
	p := sm.Update(50 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 2.5, 1e-4) || sm.CurrentState() != "walk" {
		t.Fatalf("hop 1 mid: X=%v state=%q, want 2.5/walk", p.Joints[0].Pos.X, sm.CurrentState())
	}

	// Complete hop 1 -> immediately starts hop 2 (walk -> run).
	sm.Update(50 * time.Millisecond)
	if sm.CurrentState() != "run" || !sm.IsBlending() || sm.TravelTarget() != "run" {
		t.Fatalf("hop 2 start: state=%q blending=%v target=%q", sm.CurrentState(), sm.IsBlending(), sm.TravelTarget())
	}

	// Halfway through hop 2 (walk -> run): X = 7.5.
	p = sm.Update(50 * time.Millisecond)
	if !approxEqual(p.Joints[0].Pos.X, 7.5, 1e-4) {
		t.Fatalf("hop 2 mid: X=%v, want 7.5", p.Joints[0].Pos.X)
	}

	// Complete hop 2 -> arrived at run, travel complete.
	p = sm.Update(50 * time.Millisecond)
	if sm.CurrentState() != "run" || sm.IsBlending() || sm.TravelTarget() != "" {
		t.Fatalf("after arrival: state=%q blending=%v target=%q", sm.CurrentState(), sm.IsBlending(), sm.TravelTarget())
	}
	if !approxEqual(p.Joints[0].Pos.X, 10, 1e-4) {
		t.Fatalf("arrived X = %v, want 10", p.Joints[0].Pos.X)
	}

	// SetState cancels any in-progress travel.
	sm.SetState("idle", 0)
	if !sm.Travel("run") {
		t.Fatal("second Travel(run) failed")
	}
	sm.SetState("crouch", 0)
	if sm.TravelTarget() != "" || sm.CurrentState() != "crouch" {
		t.Fatalf("after SetState: target=%q state=%q", sm.TravelTarget(), sm.CurrentState())
	}
}
