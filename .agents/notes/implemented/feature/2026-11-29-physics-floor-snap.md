# Agent Note: Physics floor snap

Status: implemented

## Problem

`World.MoveAndSlideWith` lets a walking body leave the floor at every step down or slope change, so a platformer character hops down slopes instead of following them (#1378). The first version of `MoveOptions.FloorSnapLength` probed straight down in screen space from where the body started the step rather than where it ended, snapped jumping bodies, recorded the probe's contacts even when it found no floor, and shipped `FloorStopOnSlope` and `FloorConstantSpeed` fields that did nothing.

## Decision

The snap runs only when the body was `Grounded` before the call, its velocity has no component along Up, the step ended without a floor contact and the mode is `MotionGrounded`. It sweeps the body's hull from where the step ended, against Up, by at most `FloorSnapLength`, with one slide iteration so it never slides sideways along what it hits. When the probe lands on a floor the body moves there; otherwise the probe's displacement, contacts and surface flags are discarded. `SlideResult.RealVelocity` is the projected velocity written to the body and `LastMotion` the step's displacement, snap included.

`FloorStopOnSlope` and `FloorConstantSpeed` were removed before any caller used them; they return with an implementation under #1378.

## Alternatives considered

### Snap whenever the step found no floor

Without the `Grounded` and velocity guards, a jump's first step finds the floor just below it and is pulled back, and a falling body is caught early. Godot's `floor_snap_length` uses the same guards.

### Probe with the step's slide iterations

Sliding the probe along a slope moves the body sideways by the remainder of the snap distance; a single iteration stops at the first contact.

## Consequences

Slopes and small steps keep a walking body grounded when callers set `FloorSnapLength`. Stop on slope, constant slope speed, wall blocking, platform velocity and the `platformer` integration remain open under #1378.
