# Agent Note: 3D particle simulation metadata

Status: implemented

## Problem

Particle definitions could not declare a future GPU simulation path or its CPU fallback cap.

## Decision

Add validated `simulation` and `fallbackMaxParticles` fields to 3D particle config while preserving CPU behavior.

## Alternatives considered

- Inferring GPU support from device capabilities hides author intent and fallback policy.
- Separate GPU particle files duplicate effect definitions.

## Consequences

Compute simulators can select explicit metadata without changing existing emitters. The compute simulator and capability dispatch are described in [GPU particle simulator](2026-12-03-gpu-particle-simulator-1639.md).
