package steamworks

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/nsgo/core"
)

// TestSimulatedDeckTextFieldOpensSteamKeyboard wires a Deck the way the input and gameui docs describe: RunningOnSteamDeck sets the tracker's gamepad override, and Root.SystemKeyboard opens Steam's keyboard through ShowTextInput.
func TestSimulatedDeckTextFieldOpensSteamKeyboard(t *testing.T) {
	r := newTestRoot(t)
	drv := NewFakeDriver()
	drv.SteamDeck = true
	steam := openFake(t, r.root, drv)

	tracker := input.NewDeviceTracker(nil, input.DeviceUnknown)
	if steam.RunningOnSteamDeck() {
		tracker.SetGamepadOverride(input.DeviceGamepadSteamDeck)
	}
	// Steam Input presents the built-in controls as a virtual Xbox pad.
	tracker.OnGamepadActivity("Steam Virtual Gamepad (Xbox 360)")
	if got := tracker.LastDevice(); got != input.DeviceGamepadSteamDeck {
		t.Fatalf("device on a Deck = %v, want steam_deck", got)
	}

	field := &gameui.TextField{Placeholder: "Hero name", MaxLength: 16, Height: 40}
	root := gameui.NewRoot(&gameui.VBox{Children: []gameui.Widget{field}})
	root.DeviceTracker = tracker
	root.SystemKeyboard = func(req gameui.SystemKeyboardRequest, done func(string, bool)) bool {
		return steam.ShowTextInput(req.Prompt, req.Text, uint32(req.MaxLength), req.Multiline, req.Secret, done)
	}
	root.Layout(core.Bounds{Size: core.Size{Width: 640, Height: 360}})
	root.SetFocus(field)

	if !root.Activate() {
		t.Fatal("Activate returned false")
	}
	if root.OnScreenKeyboard != nil && root.OnScreenKeyboard.IsOpen() {
		t.Fatal("the in-game keyboard opened on a Deck with Steam's keyboard available")
	}
	reqs := drv.GamepadTextInputs()
	if len(reqs) != 1 || reqs[0] != (FakeGamepadTextInput{Description: "Hero name", MaxChars: 16}) {
		t.Fatalf("Steam keyboard requests = %+v", reqs)
	}

	drv.EmitGamepadTextInput(true, "Ada", 480)
	r.frame()
	if field.Text != "Ada" {
		t.Fatalf("field text = %q, want Ada", field.Text)
	}
	if root.SystemKeyboardOpen() {
		t.Fatal("SystemKeyboardOpen still true after Steam's keyboard closed")
	}
}
