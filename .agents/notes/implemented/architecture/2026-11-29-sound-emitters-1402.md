# Agent Note: Scene sound emitters and zones

Status: implemented

## Problem

Scenes had no text representation for placed ambient emitters, listener distance culling or audio bus zones.

## Decision

`ObjectDoc` accepts `sound` and `soundZone` records. Emitters reference a sound resource and carry autoplay, loop, far distance, cutoff and Doppler intent. Zones carry bus, fade and reverb-send values for future runtime routing.

## Alternatives considered

- Per-game components would duplicate emitter lifecycle and scene validation.
- Storing raw audio paths on objects would bypass the variant and bus settings in `resource.Sound`.

## Consequences

Scene tools can validate and move sound emitter references. Runtime playback handles, live pan/Doppler, distance low-pass, registered `components.sound`, voice culling, and zone routing are documented in [sound-emitters-pan-doppler-zones-1402](../feature/2026-12-02-sound-emitters-pan-doppler-zones-1402.md).
