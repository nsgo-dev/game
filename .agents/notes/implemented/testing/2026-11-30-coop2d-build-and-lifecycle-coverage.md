# Agent Note: Co-op template lifecycle and target coverage

Status: implemented

## Problem

The merged `coop2d` template tests its transport-free room rules in process, but CI's generic template test only proves the host test target. The template's documented desktop and Web targets had no dedicated build check, and concurrent access to room snapshots during the authoritative tick had no regression coverage.

## Decision

The template keeps its current transport-free boundary while its upstream room-host and resume-token dependencies remain open. Its headless suite adds a concurrent snapshot test that runs `Room` alongside authoritative `Tick` calls and verifies sorted, complete state. The Test workflow adds a required `coop2d` matrix job that renders a fresh project, runs its tests, and builds both `linux_x64` and `web` targets. English and Chinese template guides describe these checks and the remaining transport boundary.

## Alternatives considered

- Adding a local network shim would duplicate the missing room-host contract from #1318 and could not exercise resume-token behavior from #1692.
- Relying on the generic template test leaves desktop and Web build regressions undiscovered because that lane only runs the host test target.

## Consequences

The current room lifecycle remains deterministic and transport-neutral, with explicit concurrent-state coverage. CI now verifies the generated co-op project on a desktop target and WebAssembly. Network join, lobby, per-player views and resume tokens followed in [Networked sessions in the coop2d template](../feature/2026-12-03-coop2d-networked-session.md), whose tests run against a real WebSocket listener.
