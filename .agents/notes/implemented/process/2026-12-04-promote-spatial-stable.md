# Agent Note: promote spatial to stable, keep spatial/index experimental

Status: implemented

## Problem

`pkg/spatial` is the 2D broad phase and viewport culling that `particles` and 2D games use, and `particles` cannot become stable while it is experimental. The review in #3124 asked whether `spatial` and its float64 sibling `spatial/index` were ready to freeze.

## Decision

`game/pkg/spatial` is stable from the release after this change: its row in `docs/en/stability.md` and `docs/zh/stability.md` says so, its package doc comment no longer opens with the experimental sentence, and the agent skill lists it among the stable packages. It imports only `sprite` (stable) and `internal/detmath`, `spatial.md` exists in both languages, and `examples/starburst` uses `Hash`. Its API is frozen as it is; `Quadtree` has no `QueryPairs`, which can be added later without breaking anything.

`game/pkg/spatial/index` stays experimental. It was added on 2026-12-01, no sample game uses it (only `ai/smart3d` does), and whether `spatial` should be built on it rather than keep its own float32 implementation is still open.

## Alternatives considered

- Promoting `spatial/index` with `spatial`, since the two share an API shape. It would freeze a package three days old with no sample game behind it, against the promotion rules.
- Waiting to promote `spatial` until `particles`, its main user in the module, is ready. `particles` has API changes of its own to make (#3124), and `spatial` has none, so nothing is gained by waiting.

## Consequences

- `particles` waits only on its own changes and on `quality` (#3124), no longer on `spatial`.
- A change to `spatial`'s exported API now needs a deprecation period, enforced by the `api` job in `check.yml`.
