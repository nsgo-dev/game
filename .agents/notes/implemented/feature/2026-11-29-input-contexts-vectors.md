# Agent Note: Input mapping contexts and vector actions

Status: implemented

## Problem

`input.Actions` held one flat map of action names to physical inputs (#1723). A game with walking, driving and a menu called `Bind` and `Unbind` for each action on every switch, and two bindings of the same key in different modes both fired. Movement was read as two axes, so WASD gave a diagonal of length 1.41 while a stick gave at most 1 unless the game normalized the pair itself.

## Decision

`Actions.PushContext(InputContext{Name, Priority, Bindings})`, `PopContext`, `SetContextEnabled` and `Contexts` live in `pkg/input/contexts.go`. The contexts are kept sorted by priority, highest first, and among equal priorities by push order, latest first. While any context is pushed, `Actions` evaluates `live`, a map rebuilt on every context change, `Bind`, `Unbind` and `Load`: the enabled contexts in precedence order and then the bindings made with `Bind` are merged layer by layer, and an `Input` a higher layer binds is dropped from every lower layer, so a higher context consumes its physical inputs. Inside one layer two actions may share an input, as two `Bind` calls may. Every place that read `a.bindings` for evaluation (`Step`, the assists path, `syncRaw`, `activeNow`, `keyBound` and the resample after `Load`) reads `liveBindings()`, which is `a.bindings` itself while no context is pushed, so a game that never pushes a context sees no change. A context change resamples each action without latching a press, as `Bind` does.

`BindVector(name, VectorBinding{X, Y, Raw})` and `Vector(name)` read two axes as a `math2d.Vec2`, scaled back to length 1 when longer than 1 unless `Raw` is set.

## Alternatives considered

### Context metadata alongside the flat map, with no effect on evaluation

Strongest argument: no change to the hot paths in `input.go`. Rejected: a context whose priority changes nothing is a list of names, and the issue's point is that one mode's bindings stop another's from firing.

### A standalone `Contexts` resolver that returns the winning binding for an action

Strongest argument: independent of `Actions`, easy to test. Rejected: the game would still copy the result into `Bind` on every switch, and resolving per action rather than per physical input lets two modes' different actions bound to the same key both fire.

### The highest context that binds an action replaces that action's lower bindings

Strongest argument: a menu's "confirm" on Enter would hide gameplay's "confirm" on Space. Rejected: the issue consumes physical inputs, not action names; a lower binding on an input nobody above claims keeps working.

### `Normalize bool` on `VectorBinding`

Strongest argument: names what the default does. Rejected: the issue makes normalization the default, and Go's zero value would make it opt-in, so the field is the opt-out `Raw`.

## Consequences

Per-context rebinding and `Save`/`Load` persistence, `game.yaml` `input.contexts` and `input.vectors`, fixed-step trigger evaluation with `Actions.Phase`, and the editor Input Map Contexts tab were subsequently completed in [contexts, triggers and vectors in game.yaml](2026-12-01-input-contexts-triggers-vectors-game-yaml-1723.md). Inputs are compared whole, so overlapping but unequal touch regions do not consume each other.

## Verification

`pkg/input/contexts_test.go` covers consumption across two contexts and the base bindings, popping and disabling, precedence by priority and push order, replacing a context by name, `ActionNames`, and vector normalization, `Raw` and unbinding; the rest of `go tool nsgo test ./pkg/input/...` passes unchanged.
