# Agent Note: Controller reconnect in Platformer 2D and FPS 3D

Status: implemented

## Problem

A lost controller can leave the player exposed while the Platformer 2D run or FPS 3D match continues. Both games already offer a deliberate pause state.

## Decision

Each game enables the [single-player controller loss policy](2026-11-30-action-controller-loss-policy.md) and projects it into the [native reconnect alert](2026-11-30-controller-reconnect-panel.md) while a run is active. The fixed-step loop samples input while the simulation waits. The update that clears the alert finishes before gameplay reads the input edges. Pressing Start on a replacement pad can then recover the controller without toggling manual pause on that step. FPS 3D releases its pointer lock while waiting.

Each generated project includes a versioned English and Simplified Chinese string table and a generic controller glyph from its prompt table. The two standalone module pins resolve to the main commit that contains both APIs.

## Alternatives considered

- Reuse the existing manual pause flag. It already gates gameplay, but controller recovery could undo an intentional pause and the manual pause UI lacks recovery guidance.
- Start consuming recovery in the native alert. That would let the UI dismiss itself, but the input policy also has to resume the simulation and handle the original controller returning without a button press.

## Consequences

The original controller resumes on reconnect. A replacement needs a fresh controller button press or the player can press a keyboard key. A manual pause keeps its state through that transition. The alert covers only a live run or match, so a finished game keeps its existing restart affordances. The release flow takes the standalone dependency pins to a published tag before distributing them.

## Verification

Generated modules exercise waiting, original and replacement controllers, keyboard recovery, and preservation of manual pause with `GOWORK=off`. The FPS test also checks pointer lock release.
