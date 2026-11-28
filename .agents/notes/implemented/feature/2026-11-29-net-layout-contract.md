# Agent Note: Netplay entity layout contract

Status: implemented

## Problem

Netplay's built-in state has one fixed wire layout, so games pack additional
fields into an opaque byte slice and cannot declare sync cadence or
interpolation in a reviewed project file.

## Decision

`pkg/online/netplay` accepts a strict version 1 YAML `LayoutDocument` with
named entity layouts, typed fields, quantization bounds, sync modes, and
interpolation modes. Unknown fields, duplicate names or kinds, invalid cadence,
and invalid quantization bit widths are rejected. Encoding uses the declared
field order for deterministic round trips. Wire codec generation and runtime
integration remain follow-up work.

## Alternatives considered

- Extending `ComponentState` directly was rejected because it would change the
  built-in layout and break existing peers.
- Accepting arbitrary maps was rejected because replication schemas need stable
  validation and deterministic output before code generation.

## Consequences

Projects can review and validate a stable entity replication contract before
generating codecs. The current built-in replication path remains unchanged,
and generated layouts are not yet sent by `ServerWorld` or interpolated by
`ClientWorld`.
