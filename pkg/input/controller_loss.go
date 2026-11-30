package input

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gamepad"
)

// ControllerLossPolicy configures an optional single-player pause when the last
// used controller disappears and no other controller is connected to Actions.
type ControllerLossPolicy struct {
	// Pause requests a gameplay pause until the player recovers input.
	Pause bool
	// AcceptOtherController allows a fresh button press on another controller to resume.
	AcceptOtherController bool
	// AcceptKeyboard allows a new key press to resume.
	AcceptKeyboard bool
}

type controllerLossState struct {
	policy ControllerLossPolicy
	id     int
	active bool
	lost   bool
}

// SetControllerLossPolicy configures single-player pause and recovery. A zero
// policy disables monitoring. Keeping Pause enabled preserves a pending pause.
func (a *Actions) SetControllerLossPolicy(policy ControllerLossPolicy) {
	wasPaused := a.controllerLoss.lost
	if !policy.Pause {
		a.controllerLoss = controllerLossState{}
		if wasPaused {
			a.wake()
		}
		return
	}
	a.controllerLoss.policy = policy
}

// PausedByControllerLoss reports whether gameplay should wait for input to
// recover. Keep calling Step while waiting so reconnection and replacement
// controller presses can be sampled, and gate gameplay on this result.
func (a *Actions) PausedByControllerLoss() bool {
	return a.controllerLoss.lost
}

func (a *Actions) noteNonControllerActivity(keyboard bool) {
	s := &a.controllerLoss
	if s.active || s.lost && keyboard && s.policy.AcceptKeyboard {
		s.active = false
		s.lost = false
	}
}

func (a *Actions) controllerPauseSnapshotChanged(pads []gamepad.Pad) bool {
	s := &a.controllerLoss
	if s.active {
		return !hasController(pads, s.id)
	}
	return s.lost && hasController(pads, s.id)
}

func hasController(pads []gamepad.Pad, id int) bool {
	return slices.ContainsFunc(pads, func(p gamepad.Pad) bool { return p.ID == id })
}

func (a *Actions) observeControllerLoss(pads []gamepad.Pad) {
	s := &a.controllerLoss
	if !s.policy.Pause {
		return
	}
	if cx := a.gpScope; cx != nil {
		if cx.Disposed() || core.Untracked(cx, cx.Env().Lifecycle) != core.LifecycleActive {
			return
		}
	}
	if s.active && !hasController(pads, s.id) {
		s.active = false
		s.lost = len(pads) == 0 || a.gpOne
	}
	if s.lost && hasController(pads, s.id) {
		s.active = true
		s.lost = false
	}
	var nextID int
	found := false
	for i := range pads {
		p := &pads[i]
		if a.gpOne && p.ID != a.gpID || found && p.ID >= nextID {
			continue
		}
		var previous gamepad.Pad
		if j := slices.IndexFunc(a.gpPads, func(old gamepad.Pad) bool { return old.ID == p.ID }); j >= 0 {
			previous = a.gpPads[j]
		}
		press := pressedButtons(p)&^pressedButtons(&previous)&^a.gpMuted[p.ID] != 0
		if s.lost && (!s.policy.AcceptOtherController || !press) {
			continue
		}
		if press || a.controllerStickStarted(&previous, p) {
			nextID, found = p.ID, true
		}
	}
	if found {
		s.id, s.active, s.lost = nextID, true, false
	}
}

func (a *Actions) controllerStickStarted(previous, present *gamepad.Pad) bool {
	for _, b := range a.gpAxes {
		opts := a.look.gamepad(b)
		if gamepadAxisValue(previous, b.axis, opts) == 0 && gamepadAxisValue(present, b.axis, opts) != 0 {
			return true
		}
	}
	return false
}

func (s *controllerLossState) reset() {
	s.id, s.active, s.lost = 0, false, false
}
