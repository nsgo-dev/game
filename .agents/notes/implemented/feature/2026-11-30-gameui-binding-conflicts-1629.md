# Agent Note: GameUI binding conflict policies and device labels

Status: implemented

## Problem

`gameui.SettingsMenu` replaced the selected action's binding without checking whether another action in the same control set already used that token. Players could accidentally make an action unreachable, and the controls list used generic face-button names even when the active controller had a known layout. Physical `keycode:` tokens also fell back to opaque browser code names in settings labels.

## Decision

`SettingsAction.Group` defines the conflict scope. Captures compare canonical binding tokens only against other actions in the same group, while actions in different groups may share a token. `SettingsMenuConfig.OnConflict` selects one of three policies. `ConflictSwap` is the default and gives the replaced binding to the conflicting action when that action has a binding in the captured device class. `ConflictClear` removes the captured token from the conflicting action. `ConflictRefuse` leaves capture active and reports the other action through the localized `SettingsText.ConflictStatus` message.

`SettingsMenuConfig.DeviceTracker` supplies the active controller family for action labels. The menu refreshes labels on tracker changes and while stepping gamepads, using Xbox, PlayStation, Nintendo, or generic names. `SettingsMenuConfig.Scope` lets `keycode:` labels resolve through the active keyboard layout, with readable code-name fallbacks when no scope is available.

## Alternatives considered

### Reject every duplicate binding

Strongest argument: a single rule is easy to explain and prevents all ambiguous action maps. Rejected because separate groups are useful for gameplay and menu actions that intentionally share a physical control.

### Keep generic controller labels

Strongest argument: one static label table avoids tracking device changes. Rejected because face-button names differ across controller families and generic `South`/`East` labels are harder for players to act on.

## Consequences

Rebinding can preserve a usable action map through swap or clear behavior, and games can choose refusal when they need strict one-to-one bindings. The empty group remains a valid shared scope, so callers that do not configure groups retain conflict handling among all configured actions. Settings labels follow the controller and keyboard context when the caller provides the corresponding tracker or scope. Games must localize `ConflictStatus` when they localize the rest of `SettingsText`.

## Verification

`go tool nsgo test ./pkg/gameui`, `go tool nsgo check ./pkg/gameui`, `git diff --check`, `bun run verify-notes`, and `go run ./tools/changelog check` pass.
