### Added

- `game/input`: `DeviceTracker.SetGamepadOverride` records every gamepad as one kind, so a Steam Deck whose controls Steam Input presents as a virtual Xbox pad shows Deck prompts with `SetGamepadOverride(input.DeviceGamepadSteamDeck)` (#1765).
- `game/gameui`: `Root.SystemKeyboard` opens a platform's own keyboard, such as Steam's on a Steam Deck, for gamepad text entry in place of `OnScreenKeyboard`, and `Root.SystemKeyboardOpen` reports a field waiting for its text (#1765).
- `game/online/steamworks`: `Client.ShowTextInput` opens Steam's gamepad keyboard and calls back once with the entered text, and `FakeDriver` records keyboard requests (`GamepadTextInputs`) and can refuse them (`GamepadKeyboardUnavailable`) (#1765).
