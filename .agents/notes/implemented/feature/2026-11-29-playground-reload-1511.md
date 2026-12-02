# Agent Note: playground reload and share state

Status: implemented

## Problem

The playground could restart an iframe by incrementing local state, but the lifecycle and source-fragment behavior had no tested contract. A future editor integration could change reload semantics or lose the selected source file from shared links.

## Decision

Pure TypeScript helpers define run 0 as stopped, first start as run 1, restart as an incremented run key, and source sharing as a URL fragment update that preserves the page query and path. The existing page uses these helpers for iframe keys and source-tab history updates. The browser still runs the prebuilt example and local editing remains the documented `nsgo dev` workflow.

## Alternatives considered

Adding a browser compiler or remote editor would expand the playground beyond its current static build architecture. Keeping ad hoc `setState` and string concatenation would leave restart and sharing behavior untested. The small pure contract improves reload/share behavior without claiming in-browser compilation.

## Consequences

Restart and source-tab links are deterministic and covered by Bun tests. Editable YAML overlays, client-side schema validation, and compressed URL-fragment share links extend this contract in `.agents/notes/implemented/feature/2026-12-01-playground-yaml-overlay.md`; runtime browser Go compilation remains future work.
