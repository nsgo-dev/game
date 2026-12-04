# Agent Note: TimelinePlayer scene mismatch errors carry field paths

Status: implemented

## Problem

`cutscene.NewTimelinePlayer` rejected timeline actions that did not match the supplied 2D or 3D scene with plain formatted errors. Editors and headless preview tools had to parse track and clip indices from message text, while parse-time cutscene validation already exposed structured field paths.

## Decision

Scene-target validation returns `cutscene.TimelineFieldError` with a `tracks[i]` or `tracks[i].clips[j]` field path. Its `Error` method preserves each existing message, and its `As` method exposes an equivalent `*loaderr.Error` for callers that use the loader error contract. 2D and 3D actor, camera, dimension, scene-version, Path3D, activation, animation, control, particle, and custom-target checks all identify the relevant target, action, animation, or path field. Path construction failures retain their original cause through `Unwrap`. The player's other refusals use the same type: nested cutscene and control clip loads, cycles, depth and instance caps point at `tracks[i].clips[j].cutscene`, `.animation` or `.particles`; a video cutscene at `kind`; an unregistered custom kind and an ik track in a 2D or pre-version-4 scene at `tracks[i].kind`; an ik chain at `tracks[i].upper`, `lower`, `end` or `tracks[i].clips[j].target`; and a custom factory error at `tracks[i].clips[j].custom`, extended by the factory's own `*loaderr.Error` field as parse-time validation does. A nested cutscene's own refusal stays in the chain beneath the parent's `cutscene` path, so `errors.As` names the field in the file the caller loaded.

## Alternatives considered

- Returning `*loaderr.Error` directly was rejected because its standard rendering prefixes the field path and would change the established error text.
- Adding a regular-expression parser to editor tooling was rejected because every caller would duplicate fragile knowledge of the timeline message format.

## Consequences

Callers can use `errors.As` or `loaderr.As` to locate a scene mismatch without parsing text, while existing user-facing messages remain byte-for-byte compatible. The dedicated error type adds a small public API surface and scene checks must keep their field paths aligned with the cutscene document schema.
