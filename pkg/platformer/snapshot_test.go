package platformer_test

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/physics"
	"github.com/nsgo-dev/game/pkg/platformer"
	"go.yaml.in/yaml/v3"
)

func TestControllerSnapshotRestoreRoundTrip(t *testing.T) {
	cfg := platformer.DefaultConfig()
	floor := &physics.Body{Shape: physics.BoxShape(physics.Box{X: 0, Y: 64, W: 200, H: 16})}
	world := &physics.World{}
	world.Add(floor)

	makeCtrl := func() (*physics.CharacterBody, *platformer.Controller) {
		b := &physics.Body{Shape: physics.BoxShape(physics.Box{X: 16, Y: 48, W: 12, H: 16})}
		cb := physics.NewCharacterBody(b)
		ctl, err := platformer.NewController(cb, cfg)
		if err != nil {
			t.Fatalf("NewController: %v", err)
		}
		return cb, ctl
	}

	cbA, ctlA := makeCtrl()
	dt := time.Second / 60

	// Land, run, jump, and release mid-jump so timers and jumping state are active.
	for i := range 20 {
		in := platformer.Input{Move: 1}
		if i == 5 {
			in.JumpPressed = true
			in.JumpHeld = true
		} else if i > 5 && i < 12 {
			in.JumpHeld = true
		}
		ctlA.StepWorld(in, world, nil, nil, dt)
	}

	snap := ctlA.Snapshot()
	rawYAML, err := yaml.Marshal(snap)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	var fromYAML platformer.ControllerSnapshot
	if err := yaml.Unmarshal(rawYAML, &fromYAML); err != nil {
		t.Fatalf("yaml.Unmarshal: %v", err)
	}
	rawJSON, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var fromJSON platformer.ControllerSnapshot
	if err := json.Unmarshal(rawJSON, &fromJSON); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if fromYAML != snap || fromJSON != snap {
		t.Fatalf("round-trip mismatch:\norig=%+v\nyaml=%+v\njson=%+v", snap, fromYAML, fromJSON)
	}

	cbB, ctlB := makeCtrl()
	cbB.Body.Shape = cbA.Body.Shape
	cbB.Body.VX, cbB.Body.VY = cbA.Body.VX, cbA.Body.VY
	cbB.Body.Grounded, cbB.Body.OnCeiling, cbB.Body.OnLeftWall, cbB.Body.OnRightWall = cbA.Body.Grounded, cbA.Body.OnCeiling, cbA.Body.OnLeftWall, cbA.Body.OnRightWall
	cbB.Grounded = cbA.Grounded
	if err := ctlB.Restore(fromYAML); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	for i := range 30 {
		in := platformer.Input{Move: 0.5, JumpHeld: i < 5}
		rA := ctlA.StepWorld(in, world, nil, nil, dt)
		rB := ctlB.StepWorld(in, world, nil, nil, dt)
		if rA.Jump != rB.Jump || rA.JumpCut != rB.JumpCut || cbA.Body.Shape != cbB.Body.Shape || cbA.Body.VX != cbB.Body.VX || cbA.Body.VY != cbB.Body.VY {
			t.Fatalf("step %d diverged:\nA=%+v body=%+v\nB=%+v body=%+v", i, rA, cbA.Body, rB, cbB.Body)
		}
	}
}

func TestControllerSnapshotRestoreValidation(t *testing.T) {
	b := &physics.Body{Shape: physics.BoxShape(physics.Box{X: 0, Y: 0, W: 12, H: 16})}
	ctl, err := platformer.NewController(physics.NewCharacterBody(b), platformer.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err := (*platformer.Controller)(nil).Restore(platformer.ControllerSnapshot{Version: 1}); err == nil {
		t.Error("expected error restoring nil controller")
	}
	bad := []platformer.ControllerSnapshot{
		{Version: 2},
		{Version: 1, Coyote: platformer.WindowSnapshot{Age: -time.Millisecond}},
		{Version: 1, Buffer: platformer.WindowSnapshot{Steps: -1}},
		{Version: 1, WallSide: 2},
		{Version: 1, LeftVY: float32(math.NaN())},
		{Version: 1, LeftVY: float32(math.Inf(1))},
	}
	for i, s := range bad {
		if err := ctl.Restore(s); err == nil {
			t.Errorf("case %d: expected error for invalid snapshot %+v", i, s)
		}
	}
}
