package input

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDetectSteamDeckGamepad(t *testing.T) {
	for _, name := range []string{"Steam Deck Controller", "Valve SteamDeck", "Valve Handheld"} {
		if got := DetectGamepadKind(name); got != DeviceGamepadSteamDeck || got.String() != "steam_deck" || !got.IsGamepad() {
			t.Fatalf("DetectGamepadKind(%q) = %v", name, got)
		}
	}
}

func TestSteamDeckPromptOverridesGenericGamepad(t *testing.T) {
	prompts := NewPromptTable()
	prompts.Set("confirm", DeviceGamepadGeneric, Prompt{Label: "[A]", Glyph: "A"})
	prompts.Set("confirm", DeviceGamepadSteamDeck, Prompt{Label: "[A]", Glyph: "Deck A"})
	if got := prompts.Prompt("confirm", DeviceGamepadSteamDeck); got.Glyph != "Deck A" {
		t.Fatalf("Steam Deck prompt = %+v, want Deck A", got)
	}
}

func TestGamepadOverrideSwitchesPromptsToSteamDeck(t *testing.T) {
	prompts := NewPromptTable()
	prompts.Set("confirm", DeviceGamepadXbox, Prompt{Label: "[A]", Glyph: "Xbox A"})
	prompts.Set("confirm", DeviceGamepadSteamDeck, Prompt{Label: "[A]", Glyph: "Deck A"})

	tracker := NewDeviceTracker(nil, DeviceUnknown)
	// Steam Input presents the Deck's built-in controls as a virtual Xbox pad.
	tracker.OnGamepadActivity("Steam Virtual Gamepad (Xbox 360)")
	if got := prompts.PromptFor("confirm", tracker); got.Glyph != "Xbox A" {
		t.Fatalf("before override prompt = %+v, want Xbox A", got)
	}

	var changes []DeviceKind
	tracker.OnChange(func(d DeviceKind) { changes = append(changes, d) })
	tracker.SetGamepadOverride(DeviceGamepadSteamDeck)
	if got := tracker.GamepadOverride(); got != DeviceGamepadSteamDeck {
		t.Fatalf("GamepadOverride = %v", got)
	}
	if got := tracker.LastDevice(); got != DeviceGamepadSteamDeck {
		t.Fatalf("current gamepad after override = %v, want steam_deck", got)
	}
	if got := prompts.PromptFor("confirm", tracker); got.Glyph != "Deck A" {
		t.Fatalf("after override prompt = %+v, want Deck A", got)
	}

	tracker.OnKey(core.KeyEvent{})
	tracker.OnGamepadActivity("Microsoft X-Box 360 pad")
	tracker.OnKey(core.KeyEvent{})
	tracker.OnGamepad(DeviceGamepadPlayStation)
	if got := tracker.LastDevice(); got != DeviceGamepadSteamDeck {
		t.Fatalf("gamepad activity under override = %v, want steam_deck", got)
	}
	want := []DeviceKind{DeviceGamepadSteamDeck, DeviceKeyboard, DeviceGamepadSteamDeck, DeviceKeyboard, DeviceGamepadSteamDeck}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}

	tracker.SetGamepadOverride(DeviceKeyboard)
	if got := tracker.GamepadOverride(); got != DeviceUnknown {
		t.Fatalf("non-gamepad override kept as %v", got)
	}
	tracker.OnGamepadActivity("Xbox Wireless Controller")
	if got := tracker.LastDevice(); got != DeviceGamepadXbox {
		t.Fatalf("after clearing override = %v, want xbox", got)
	}
}

func TestGamepadOverrideLeavesNonGamepadDevice(t *testing.T) {
	tracker := NewDeviceTracker(nil, DeviceMouse)
	tracker.SetGamepadOverride(DeviceGamepadSteamDeck)
	if got := tracker.LastDevice(); got != DeviceMouse {
		t.Fatalf("override changed a mouse device to %v", got)
	}
}
