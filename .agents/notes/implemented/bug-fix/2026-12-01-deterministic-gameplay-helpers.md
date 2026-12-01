# Agent Note: deterministic gameplay helper arithmetic

Status: implemented

## Problem

The random range, spawn ring, loot soft-pity, and spatial circle helpers used
multiply-add expressions or architecture-dependent math functions in simulation
paths. On arm64 these can contract to FMA instructions and round differently
from amd64.

## Decision

Route the affected operations through `internal/detmath`, add a fixed-seed
golden covering all four packages, and disassemble the linked helper code on
arm64 to reject fused multiply-add instructions.

## Consequences

The helpers now use the same explicit two-rounding arithmetic and deterministic
trigonometry already used by the physics packages. The golden and objdump test
make future regressions visible on the architecture that performs contraction.

## Alternatives considered

Leaving the expressions in place was rejected because local repeated-run
determinism cannot detect an amd64/arm64 rounding difference. Replacing all
floating-point gameplay state with fixed-point arithmetic was rejected as a
larger incompatible API change.
