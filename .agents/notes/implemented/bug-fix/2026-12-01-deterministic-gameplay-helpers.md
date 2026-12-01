# Agent Note: deterministic gameplay helper arithmetic

Status: implemented

## Problem

The random, spawn, loot, and spatial packages (`pkg/random`, `pkg/spawn`,
`pkg/loot`, `pkg/spatial`, and `pkg/spatial/index`) contained multiply-add
expressions or architecture-dependent math functions in simulation paths. On
arm64 these can contract to FMA instructions and round differently from amd64.

## Decision

Route the affected operations through `internal/detmath` or explicit float
conversions, add a fixed-seed golden covering these packages, and disassemble
all five packages plus `internal/detmath` on arm64 (with non-vacuous sentinel
checks) to reject any fused multiply-add instructions.

## Consequences

The helpers now use the same explicit two-rounding arithmetic and deterministic
trigonometry already used by the physics packages. The golden and objdump test
make future regressions visible on the architecture that performs contraction.

## Alternatives considered

Leaving the expressions in place was rejected because local repeated-run
determinism cannot detect an amd64/arm64 rounding difference. Replacing all
floating-point gameplay state with fixed-point arithmetic was rejected as a
larger incompatible API change.
