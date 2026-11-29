# Agent Note: skeletal animation events

Status: implemented

## Problem

Skeletal clips had no deterministic callback markers for footsteps, impacts or gameplay timing.

## Decision

Add `AnimationEvent` markers and a `Skeleton.OnEvent` callback that fires when fixed-step playback crosses each marker.

The markers are part of the rig file: an animation's optional `events` list holds `{time, name}` records in increasing time order, each within `[0, duration]` with a non-empty name, and `Encode` writes them back in the same order as one-line flow mappings, so a round trip is byte-identical. The format version stays 1 because older rigs have no `events` and older readers refuse the unknown field instead of dropping it. Validation lives in `compile`, so code-built rigs passed to `NewSkeleton` or `Encode` obey the same rules.

Each `Update` fires the events in the half-open playback interval `[from, from+dt)`, unwrapped across loop passes: an event at time 0 fires on the first step, a looping animation fires every event once per pass even when one step wraps past the end, and a one-shot animation also fires the events at its end on the step that finishes it. The first version compared `prev < t <= cur` on the wrapped time, so a looping animation never fired the events between its last step and the wrap, and an event at 0 never fired.

## Consequences

Gameplay can react to authored event times without reading private playback state. Existing rigs and playback remain compatible.

## Alternatives considered

- Poll animation time from game code, which duplicates timing and drifts at loop boundaries.
- Fire events during seeking, which would make editor scrubbing mutate gameplay state.
- Fire on the closed interval `(prev, cur]` of wrapped time, as the first version did; it loses every event crossed by the wrap.
