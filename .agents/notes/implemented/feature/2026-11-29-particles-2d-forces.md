# Agent Note: Deterministic 2D particle forces

Status: implemented

## Problem

The 2D emitter supported gravity but could not slow particles or create radial and vortex-like motion without custom per-particle code.

Two pull requests for #1376 (#2244 and #2245) landed together and left the emitter with two sets of fields for the same forces: scalar `Damping`, `RadialAccel` and `TangentialAccel` (YAML `damping`, `radialAccel`, `tangentialAccel`), and the `Min`/`Max` ranges. Both were applied in the same step with different damping laws (a speed drop for the ranges, an exponential factor for the scalars) and different centres (the emitter's position for the ranges, the coordinate origin for the scalars), and the ranges were interpolated from `Min` at birth to `Max` at death rather than sampled per particle. In local space the ranges measured the radial direction from `X`, `Y` although local particles are relative to the origin.

## Decision

`Emitter` and `Config` carry one set of force controls, the ranges `DampingMin`/`DampingMax`, `RadialAccelMin`/`RadialAccelMax` and `TangentialAccelMin`/`TangentialAccelMax`, written in the versioned emitter YAML as `dampingMin` through `tangentialAccelMax`. Each particle picks one value from each range at spawn with `Emitter.randFloat`, like `SpeedMin`/`SpeedMax` and `RotationSpeedMin`/`RotationSpeedMax`; a range whose `Max` is not above `Min` draws nothing from the PRNG, so emitters without forces keep their exact particle sequence.

Forces are applied during the fixed-step update after gravity and before movement. Damping lowers the speed by `damping * dt` and stops at zero, as Godot's `CPUParticles2D` damping does; a non-positive damping does nothing. Radial and tangential accelerations act along and across the direction from the emitter's position, which is `X`, `Y` in world space and the origin in local space, and do nothing for a particle exactly at that position.

The scalar fields are removed. They never shipped in a release (both changes were still fragments in `changelog.d`), so no emitter file or game depends on them, and their YAML keys are now refused as unknown fields.

## Alternatives considered

- **Keep both sets of fields**: no file breaks, but two damping laws and two centres for the same named force cannot both be what an author means, and every editor and schema would have to explain the difference.
- **Keep the scalars and drop the ranges**: smaller surface, but #1376 asks for a range per force, as every other per-particle value in the emitter has.
- **Interpolate the range over each particle's life**: gives forces that change with age, but that is what curves are for (#1376 lists a speed curve separately), and it made `Min`/`Max` mean something different here from every other range in the emitter.
- **Expose only a callback per particle**: flexible but allocates or couples game code to internal particle iteration.
- **Use nondeterministic noise immediately**: rejected because replayed particle motion must remain deterministic from the emitter seed and fixed-step sequence.

## Consequences

Fire, explosions and vortex effects can be authored through emitter fields. Turbulence, orbit velocity, attractors, flipbooks, prewarm and image emission remain follow-up work in #1376.

## Verification

`TestParticleForcesMatchAnalyticMotion` checks one fixed step of each force against its analytic velocity in world and local space, and that damping stops a particle without reversing it; `TestParticleForceRangesPickOneValuePerParticle` checks that a range varies per particle and that two emitters with the same seed match; `TestConfigSurvivesEmitterAndYAML` round-trips the ranges.
